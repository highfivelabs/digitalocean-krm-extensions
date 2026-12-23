// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

func TestDatabaseClusterResizeAndMaintenanceSettle(t *testing.T) {
	kinds, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(kinds.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "DatabaseCluster" })
	if index < 0 {
		t.Fatal("missing DatabaseCluster descriptor")
	}
	kind := &kinds.Kinds[index]

	const oldSize, newSize = "db-s-1vcpu-1gb", "db-s-2vcpu-4gb"
	const itemPath = "/v2/databases/database-id"
	type database struct {
		ID     string            `json:"id"`
		Size   string            `json:"size"`
		Nodes  int               `json:"num_nodes"`
		Status string            `json:"status"`
		Window map[string]string `json:"maintenance_window"`
	}
	current := database{ID: "database-id", Size: oldSize, Nodes: 1, Status: "creating",
		Window: map[string]string{"day": "monday", "hour": "10:00"}}
	maintenanceWrites := 0
	var mu sync.Mutex
	resizes, pendingReads := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch req.Method + " " + req.URL.Path {
		case "POST /v2/databases":
			var fields map[string]any
			if err := json.NewDecoder(req.Body).Decode(&fields); err != nil ||
				fields["maintenance_window"] != nil || fields["size"] != oldSize {
				t.Errorf("create request = %v, %v", fields, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]database{"database": current})
		case "GET " + itemPath:
			if current.Status == "creating" {
				current.Status = "online"
			}
			if current.Status == "resizing" {
				pendingReads++
				if pendingReads == 3 {
					current.Size, current.Status = newSize, "online"
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]database{"database": current})
		case "PUT " + itemPath + "/maintenance":
			var fields map[string]string
			if err := json.NewDecoder(req.Body).Decode(&fields); err != nil ||
				len(fields) != 2 || (fields["day"] != "tuesday" && fields["day"] != "wednesday") ||
				fields["hour"] != "14:00" || current.Status != "online" {
				t.Errorf("maintenance request = %v, %v, API state = %s", fields, err, current.Status)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			maintenanceWrites++
			current.Window = fields
			w.WriteHeader(http.StatusNoContent)
		case "PUT " + itemPath + "/resize":
			if current.Window["day"] != "wednesday" || maintenanceWrites != 2 {
				t.Error("resize began before the updated maintenance window was applied")
			}
			var fields map[string]any
			if err := json.NewDecoder(req.Body).Decode(&fields); err != nil ||
				len(fields) != 2 || fields["size"] != newSize || fields["num_nodes"] != float64(1) {
				t.Errorf("resize request = %v, %v", fields, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			resizes++
			if resizes != 1 {
				t.Error("resize submitted again")
			}
			current.Status = "resizing"
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected API call %s %s", req.Method, req.URL.Path)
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
	mapper.Add(kinds.ConnectionGVK(), meta.RESTScopeNamespace)
	db := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"size": oldSize, "num_nodes": int64(1), "resize_in_place": true,
		"maintenance_window": map[string]any{"day": "tuesday", "hour": "14:00"},
	}}}
	db.SetGroupVersionKind(kind.GVK())
	db.SetNamespace("default")
	db.SetName("database")
	conn := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"baseURL": server.URL, "secretRef": map[string]any{"name": "credentials"},
	}}}
	conn.SetGroupVersionKind(kinds.ConnectionGVK())
	conn.SetNamespace("default")
	conn.SetName("default")
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "credentials"}, Data: map[string][]byte{"token": []byte("fake")}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(mapper).
		WithObjects(db, conn, secret).WithStatusSubresource(db).Build()
	r := &reconciler.Reconciler{Client: c, Kind: kind, Vendor: Vendor, Connection: kinds.ConnectionGVK()}
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)}
	checkReady := func(want string) {
		t.Helper()
		if _, err := r.Reconcile(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(t.Context(), req.NamespacedName, db); err != nil {
			t.Fatal(err)
		}
		conditions, _, err := unstructured.NestedSlice(db.Object, "status", "conditions")
		if err != nil || len(conditions) == 0 || conditions[0].(map[string]any)["status"] != want {
			t.Fatalf("want Ready=%s, got %v (%v)", want, conditions, err)
		}
	}
	checkReady("False")
	checkReady("True")
	if err := unstructured.SetNestedField(db.Object, "wednesday", "spec", "maintenance_window", "day"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(db.Object, newSize, "spec", "size"); err != nil {
		t.Fatal(err)
	}
	if err := c.Update(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	checkReady("False")
	checkReady("False")
	checkReady("True")
	checkReady("True")
}

// Autoscaled storage is never resized back down to the spec's smaller value.
func TestDatabaseClusterKeepsGrownStorage(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "DatabaseCluster" })
	if index < 0 {
		t.Fatal("missing DatabaseCluster descriptor")
	}
	kind := &file.Kinds[index]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			t.Errorf("unexpected API call %s %s", req.Method, req.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"storage_size_mib":71680}}`))
	}))
	defer server.Close()
	api := rest.New(Vendor, server.URL, map[string]string{"token": "fake"})
	for _, tt := range []struct {
		id         string
		spec, want int64
	}{
		{id: "database-id", spec: 61440, want: 71680},
		{id: "database-id", spec: 81920, want: 81920},
		{id: "", spec: 61440, want: 61440},
	} {
		body := map[string]any{"storage_size_mib": tt.spec}
		if err := keepGrownDatabaseStorage(t.Context(), api, kind, map[string]string{kind.ID.Param: tt.id}, body); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(body["storage_size_mib"]); got != fmt.Sprint(tt.want) {
			t.Errorf("id %q, spec %d: storage = %s, want %d", tt.id, tt.spec, got, tt.want)
		}
	}
}

func TestMaintenanceHourAsWritten(t *testing.T) {
	for _, tt := range []struct{ observed, desired, want string }{
		{"14:00:00", "14:00", "14:00"},
		{"14:00:00", "14:00:00", "14:00:00"},
		{"15:00:00", "14:00", "15:00:00"},
	} {
		fields := map[string]json.RawMessage{"database": json.RawMessage(
			`{"size":"small","maintenance_window":{"day":"monday","hour":"` + tt.observed + `"}}`)}
		if err := maintenanceHourAsWritten(fields, tt.desired); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Size   string            `json:"size"`
			Window map[string]string `json:"maintenance_window"`
		}
		if err := json.Unmarshal(fields["database"], &got); err != nil {
			t.Fatal(err)
		}
		if got.Window["hour"] != tt.want || got.Window["day"] != "monday" || got.Size != "small" {
			t.Errorf("observed %s, desired %s: got %v", tt.observed, tt.desired, got)
		}
	}
}
