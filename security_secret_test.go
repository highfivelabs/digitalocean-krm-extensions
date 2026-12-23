// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

func TestSecuritySecretUsesCurrentVersionAndReplacesValues(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "SecuritySecret" })
	if i == -1 {
		t.Fatal("missing SecuritySecret descriptor")
	}
	kind := &file.Kinds[i]
	const (
		collection = "/v2/security/secrets"
		item       = collection + "/app-credentials"
		value      = "rehearsal-input-value"
		foreign    = "rehearsal-extra-value"
	)

	var state sync.Mutex
	var version, puts int
	var active map[string]string
	var conflict bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		state.Lock()
		defer state.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch req.Method + " " + req.URL.Path {
		case "POST " + collection, "PUT " + item:
			var body struct {
				Name    string
				Region  string
				Version int
				Values  map[string]string
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Region != "nyc3" || !maps.Equal(body.Values, map[string]string{"example.key": value}) {
				t.Error("write did not contain the expected region and complete secret map")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.Method == http.MethodPut {
				puts++
				if body.Version != version || body.Name != "" {
					t.Error("update did not carry the current version or tried to rename the secret")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if conflict {
					conflict = false
					version++
					w.WriteHeader(http.StatusConflict)
					_ = json.NewEncoder(w).Encode(map[string]any{"message": foreign})
					return
				}
			} else if body.Version != 0 || body.Name != "app-credentials" {
				t.Error("create did not contain the expected name or contained a version")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			active = body.Values
			version++
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "app-credentials", "region": "nyc3", "version": version})
		case "GET " + item:
			if req.URL.Query().Get("region") != "nyc3" {
				t.Error("read did not supply the region")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"secret": "app-credentials", "region": "nyc3", "version": version, "values": active,
			})
		default:
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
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
		"name": "app-credentials", "region": "nyc3",
		"secretRefs":     map[string]any{"values": map[string]any{"name": "input", "key": "json"}},
		"writeSecretRef": map[string]any{"name": "output"},
	}}}
	obj.SetGroupVersionKind(kind.GVK())
	obj.SetNamespace("default")
	obj.SetName("example")
	conn := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"baseURL": server.URL, "secretRef": map[string]any{"name": "connection-secret"},
	}}}
	conn.SetGroupVersionKind(file.ConnectionGVK())
	conn.SetNamespace("default")
	conn.SetName("default")
	creds := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "connection-secret"},
		Data: map[string][]byte{"token": []byte("fake")}}
	input := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "input"},
		Data: map[string][]byte{"json": []byte(`{"example.key":"` + value + `"}`)}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(mapper).
		WithObjects(obj, conn, creds, input).WithStatusSubresource(obj).Build()
	r := &reconciler.Reconciler{Client: c, Kind: kind, Vendor: Vendor, Connection: file.ConnectionGVK(), Hooks: Hooks[kind.Kind]}
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(obj)}
	run := func(wantPuts int, wantFailure bool) {
		t.Helper()
		if _, err := r.Reconcile(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(t.Context(), req.NamespacedName, obj); err != nil {
			t.Fatal(err)
		}
		status, _, err := unstructured.NestedMap(obj.Object, "status")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(status)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), value) || strings.Contains(string(raw), foreign) {
			t.Fatal("secret values reached status")
		}
		if got := strings.Contains(string(raw), "SyncFailed"); got != wantFailure {
			t.Fatalf("failure condition present = %v, want %v", got, wantFailure)
		}
		state.Lock()
		defer state.Unlock()
		if puts != wantPuts {
			t.Fatalf("made %d updates, want %d", puts, wantPuts)
		}
	}
	run(0, false)
	run(0, false)
	var output corev1.Secret
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "output"}, &output); err != nil {
		t.Fatal(err)
	}
	var exported map[string]string
	if err := json.Unmarshal(output.Data["values"], &exported); err != nil || !maps.Equal(exported, map[string]string{"example.key": value}) {
		t.Fatal("output Secret does not contain the configured values")
	}

	state.Lock()
	active["extra"] = foreign
	version++
	conflict = true
	state.Unlock()

	run(1, true)
	run(2, false)
	run(2, false)
	state.Lock()
	defer state.Unlock()
	if _, found := active["extra"]; found {
		t.Fatal("an unmanaged key remains in the replaced secret")
	}
}
