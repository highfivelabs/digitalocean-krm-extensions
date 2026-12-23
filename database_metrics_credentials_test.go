// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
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

func TestDatabaseMetricsCredentialsProtectValues(t *testing.T) {
	const (
		path     = "/v2/databases/metrics/credentials"
		user     = "basic_auth_username"
		password = "basic_auth_password"
		initial  = "rehearsal-current"
		rotated  = "rehearsal-rotated"
		rejected = "rehearsal-rejected"
	)

	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "DatabaseMetricsCredentials" })
	if i == -1 {
		t.Fatal("missing DatabaseMetricsCredentials descriptor")
	}
	kind := &file.Kinds[i]
	var active atomic.Value
	active.Store(initial)
	var puts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.Method + " " + req.URL.Path {
		case "GET " + path:
		case "PUT " + path:
			puts.Add(1)
			var update struct {
				Credentials map[string]string
			}
			if err := json.NewDecoder(req.Body).Decode(&update); err != nil || len(update.Credentials) != 2 || update.Credentials[user] != "rehearsal-user" {
				t.Error("unexpected credentials update body")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if update.Credentials[password] == rejected {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_ = json.NewEncoder(w).Encode(map[string]any{"message": rejected})
				return
			}
			active.Store(update.Credentials[password])
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"credentials": map[string]any{
			user: "rehearsal-user", password: active.Load(),
		}})
	}))
	defer server.Close()

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(kind.GVK(), meta.RESTScopeNamespace)
	mapper.Add(file.ConnectionGVK(), meta.RESTScopeNamespace)
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"writeSecretRef": map[string]any{"name": "metrics-output"},
	}}}
	obj.SetGroupVersionKind(kind.GVK())
	obj.SetNamespace("default")
	obj.SetName("account")
	conn := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"baseURL": server.URL, "secretRef": map[string]any{"name": "connection-secret"},
	}}}
	conn.SetGroupVersionKind(file.ConnectionGVK())
	conn.SetNamespace("default")
	conn.SetName("default")
	connSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "connection-secret"},
		Data: map[string][]byte{"token": []byte("fake")}}
	input := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "metrics-input"},
		Data: map[string][]byte{"username": []byte("rehearsal-user"), "password": []byte(rotated)}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(mapper).
		WithObjects(obj, conn, connSecret, input).WithStatusSubresource(obj).Build()
	r := &reconciler.Reconciler{Client: c, Kind: kind, Vendor: Vendor, Connection: file.ConnectionGVK(), Hooks: Hooks[kind.Kind]}
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(obj)}
	run := func(wantPuts int32, wantSecret string, wantFailure bool) {
		t.Helper()
		if _, err := r.Reconcile(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(t.Context(), req.NamespacedName, obj); err != nil {
			t.Fatal(err)
		}
		if got := puts.Load(); got != wantPuts {
			t.Fatalf("sent %d writes, want %d", got, wantPuts)
		}
		status, _, err := unstructured.NestedMap(obj.Object, "status")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(status)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{initial, rotated, rejected, "rehearsal-user"} {
			if strings.Contains(string(raw), value) {
				t.Fatal("credentials exposed in object status")
			}
		}
		if got := strings.Contains(string(raw), "SyncFailed"); got != wantFailure {
			t.Fatalf("failure condition present = %v, want %v", got, wantFailure)
		}
		var output corev1.Secret
		if err := c.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "metrics-output"}, &output); err != nil {
			t.Fatal(err)
		}
		if string(output.Data["credentials."+password]) != wantSecret || string(output.Data["credentials."+user]) != "rehearsal-user" {
			t.Fatal("the output Secret does not have the requested credential pair")
		}
	}
	run(0, initial, false)
	refs := map[string]any{
		"credentials." + user:     map[string]any{"name": "metrics-input", "key": "username"},
		"credentials." + password: map[string]any{"name": "metrics-input", "key": "password"},
	}
	if err := unstructured.SetNestedMap(obj.Object, refs, "spec", "secretRefs"); err != nil {
		t.Fatal(err)
	}
	if err := c.Update(t.Context(), obj); err != nil {
		t.Fatal(err)
	}
	run(1, rotated, false)
	run(1, rotated, false)
	input.Data["password"] = []byte(rejected)
	if err := c.Update(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	run(2, rotated, true)
}
