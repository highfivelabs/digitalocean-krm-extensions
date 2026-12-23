// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// apiHarness reconciles one object of a kind, hooks included, against a
// hand-written stand-in for DigitalOcean's API that a test can give the
// behavior the generated fake does not have: a field answered in another
// place than it is written, a status that takes time.
type apiHarness struct {
	t      *testing.T
	client client.Client
	run    *reconciler.Reconciler
	object *unstructured.Unstructured

	mu     sync.Mutex
	writes []string
}

// newAPIHarness serves answer: the JSON for a call, given its "METHOD path"
// and decoded body, or nil for a 404.
func newAPIHarness(t *testing.T, kindName string, spec map[string]any, answer func(call string, body map[string]any) any) *apiHarness {
	t.Helper()
	kinds, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(kinds.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == kindName })
	if index < 0 {
		t.Fatalf("missing %s descriptor", kindName)
	}
	kind := &kinds.Kinds[index]
	h := &apiHarness{t: t}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
		}
		var body map[string]any
		if len(raw) > 0 && json.Unmarshal(raw, &body) != nil {
			t.Errorf("%s %s: body is not an object: %s", req.Method, req.URL.Path, raw)
		}
		call := req.Method + " " + req.URL.Path
		if req.Method != http.MethodGet {
			h.writes = append(h.writes, call+" "+string(raw))
		}
		result := answer(call, body)
		w.Header().Set("Content-Type", "application/json")
		if result == nil {
			w.WriteHeader(http.StatusNotFound)
			result = map[string]any{"id": "not_found", "message": "not found"}
		}
		if err := json.NewEncoder(w).Encode(result); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(kind.GVK(), meta.RESTScopeNamespace)
	mapper.Add(kinds.ConnectionGVK(), meta.RESTScopeNamespace)
	mapper.Add(corev1.SchemeGroupVersion.WithKind("Secret"), meta.RESTScopeNamespace)
	h.object = &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	h.object.SetGroupVersionKind(kind.GVK())
	h.object.SetNamespace("default")
	h.object.SetName("example")
	h.object.SetUID("00000000-0000-4000-8000-000000000001")
	conn := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"baseURL": server.URL, "secretRef": map[string]any{"name": "credentials"},
	}}}
	conn.SetGroupVersionKind(kinds.ConnectionGVK())
	conn.SetNamespace("default")
	conn.SetName("default")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"},
		Data:       map[string][]byte{"token": []byte("fake")},
	}
	h.client = fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(mapper).
		WithObjects(h.object, conn, secret).WithStatusSubresource(h.object).Build()
	h.run = &reconciler.Reconciler{Client: h.client, Kind: kind, Vendor: Vendor, Connection: kinds.ConnectionGVK(), Hooks: Hooks[kindName]}
	return h
}

// sync reconciles once and returns the writes the API saw and the Ready
// condition's status and message.
func (h *apiHarness) sync() (writes []string, ready, message string) {
	h.t.Helper()
	h.mu.Lock()
	h.writes = nil
	h.mu.Unlock()
	key := client.ObjectKeyFromObject(h.object)
	_, runErr := h.run.Reconcile(h.t.Context(), reconcile.Request{NamespacedName: key})
	if err := h.client.Get(h.t.Context(), key, h.object); err != nil {
		h.t.Fatal(err)
	}
	conditions, _, err := unstructured.NestedSlice(h.object.Object, "status", "conditions")
	if err != nil || len(conditions) == 0 {
		h.t.Fatalf("no conditions: %v, reconcile: %v", err, runErr)
	}
	condition, _ := conditions[0].(map[string]any)
	ready, _ = condition["status"].(string)
	message, _ = condition["message"].(string)
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.writes), ready, message
}

// set changes one spec field.
func (h *apiHarness) set(value any, fields ...string) {
	h.t.Helper()
	if err := unstructured.SetNestedField(h.object.Object, value, append([]string{"spec"}, fields...)...); err != nil {
		h.t.Fatal(err)
	}
	if err := h.client.Update(h.t.Context(), h.object); err != nil {
		h.t.Fatal(err)
	}
}
