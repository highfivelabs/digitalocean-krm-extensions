// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestFunctionNamespaceKeyStaysInSecret(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "FunctionNamespace" })
	if index < 0 {
		t.Fatal("missing FunctionNamespace descriptor")
	}
	kind := &file.Kinds[index]
	const key = "fake-namespace-output"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body := map[string]string{"namespace": "fn-example", "label": "example", "region": "nyc1"}
		switch req.Method + " " + req.URL.Path {
		case "POST /v2/functions/namespaces":
			body["key"] = key
		case "GET /v2/functions/namespaces/fn-example":
		default:
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"namespace": body})
	}))
	defer server.Close()

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(kind.GVK(), meta.RESTScopeNamespace)
	mapper.Add(file.ConnectionGVK(), meta.RESTScopeNamespace)
	function := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"label": "example", "region": "nyc1", "writeSecretRef": map[string]any{"name": "namespace-output"},
	}}}
	function.SetGroupVersionKind(kind.GVK())
	function.SetNamespace("default")
	function.SetName("example")
	conn := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"baseURL": server.URL, "secretRef": map[string]any{"name": "connection-secret"},
	}}}
	conn.SetGroupVersionKind(file.ConnectionGVK())
	conn.SetNamespace("default")
	conn.SetName("default")
	creds := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "connection-secret"}, Data: map[string][]byte{"token": []byte("fake")}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(mapper).
		WithObjects(function, conn, creds).WithStatusSubresource(function).Build()
	r := &reconciler.Reconciler{Client: c, Kind: kind, Vendor: Vendor, Connection: file.ConnectionGVK()}
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(function)}
	for range 2 {
		if _, err := r.Reconcile(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(t.Context(), req.NamespacedName, function); err != nil {
			t.Fatal(err)
		}
		if _, present, err := unstructured.NestedString(function.Object, "status", "atProvider", "key"); err != nil || present {
			t.Fatalf("namespace key exposed in status, present=%v, err=%v", present, err)
		}
		var secret corev1.Secret
		if err := c.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "namespace-output"}, &secret); err != nil {
			t.Fatal(err)
		}
		if string(secret.Data["key"]) != key {
			t.Fatal("namespace key did not survive in the output Secret")
		}
	}
}
