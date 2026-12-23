// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema/cel"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	celconfig "k8s.io/apiserver/pkg/apis/cel"
)

// updateErrors is what the API server's validation rules answer when an
// object of the CRD changes from one spec to another.
func updateErrors(t *testing.T, crdFile string, from, to map[string]any) error {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("config/crds", crdFile))
	if err != nil {
		t.Fatal(err)
	}
	var crd apiextensionsv1.CustomResourceDefinition
	if err := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096).Decode(&crd); err != nil {
		t.Fatal(err)
	}
	var props apiextensions.JSONSchemaProps
	if err := apiextensionsv1.Convert_v1_JSONSchemaProps_To_apiextensions_JSONSchemaProps(crd.Spec.Versions[0].Schema.OpenAPIV3Schema, &props, nil); err != nil {
		t.Fatal(err)
	}
	structural, err := schema.NewStructural(&props)
	if err != nil {
		t.Fatal(err)
	}
	validator := cel.NewValidator(structural, true, celconfig.PerCallLimit)
	errs, _ := validator.Validate(t.Context(), nil, structural,
		map[string]any{"spec": to}, map[string]any{"spec": from}, celconfig.RuntimeCELCostBudget)
	return errs.ToAggregate()
}

// The rules that keep a field from changing also run on every update that
// leaves it alone, the controller's own finalizer and status included. The
// field may be absent then: set by reference instead.
func TestImmutableFieldsByReference(t *testing.T) {
	reference := func(name string) map[string]any { return map[string]any{"kind": "Example", "name": name} }
	for _, tt := range []struct {
		crd, field string
		rest       map[string]any
	}{
		{"action.digitalocean.hfl.dev_actiongatewaymcpservertoolpolicies.yaml", "serverRef",
			map[string]any{"enabledToolSlugs": []any{}}},
		{"harness.digitalocean.hfl.dev_harnesstemplates.yaml", "name",
			map[string]any{"base_template": "base", "source_oci_ref": "registry.example.com/image:1"}},
	} {
		spec := func(set map[string]any) map[string]any {
			for field, value := range tt.rest {
				set[field] = value
			}
			return set
		}
		direct := func(value string) map[string]any { return spec(map[string]any{tt.field: value}) }
		referred := func(name string) map[string]any {
			return spec(map[string]any{"fieldRefs": map[string]any{tt.field: reference(name)}})
		}
		for _, update := range []struct {
			name     string
			from, to map[string]any
			allowed  bool
		}{
			{"same value", direct("a"), direct("a"), true},
			{"other value", direct("a"), direct("b"), false},
			{"same reference", referred("a"), referred("a"), true},
			{"other reference", referred("a"), referred("b"), false},
			{"value to reference", direct("a"), referred("a"), false},
			{"reference to value", referred("a"), direct("a"), false},
			{"another field's reference", direct("a"),
				spec(map[string]any{tt.field: "a", "fieldRefs": map[string]any{"other": reference("b")}}), true},
		} {
			err := updateErrors(t, tt.crd, update.from, update.to)
			if (err == nil) != update.allowed {
				t.Errorf("%s, %s: allowed %v, want %v (%v)", tt.crd, update.name, err == nil, update.allowed, err)
			}
		}
	}
}
