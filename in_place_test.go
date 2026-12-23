// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// managedBefore marks the harness's object as one an older manager created
// and synced: it has the resource's ID, and no create is due.
func (h *apiHarness) managedBefore(id string) {
	h.t.Helper()
	if err := unstructured.SetNestedField(h.object.Object, id, "status", "id"); err != nil {
		h.t.Fatal(err)
	}
	if err := h.client.Status().Update(h.t.Context(), h.object); err != nil {
		h.t.Fatal(err)
	}
}

// Before these kinds had calls that change them in place, a manifest that
// differed from the running resource was only reported. A new manager must
// not start acting on it by itself.
func TestExistingResourcesChangeOnlyByOptIn(t *testing.T) {
	for _, tt := range []struct {
		name, kind, path, envelope, optIn string
		spec, running                     map[string]any
		want                              string
	}{
		{
			name: "database scaled up outside Kubernetes", kind: "DatabaseCluster", path: "/v2/databases/id-1", envelope: "database", optIn: "resize_in_place",
			spec:    map[string]any{"name": "main", "engine": "pg", "region": "nyc3", "size": "db-s-1vcpu-1gb", "num_nodes": int64(1)},
			running: map[string]any{"id": "id-1", "name": "main", "engine": "pg", "region": "nyc3", "size": "db-s-4vcpu-8gb", "num_nodes": 3, "status": "online"},
			want:    `PUT /v2/databases/id-1/resize {"num_nodes":1,"size":"db-s-1vcpu-1gb"}`,
		},
		{
			name: "Kubernetes version ahead of the cluster", kind: "KubernetesCluster", path: "/v2/kubernetes/clusters/id-1", envelope: "kubernetes_cluster", optIn: "upgrade_in_place",
			spec: map[string]any{"name": "main", "region": "nyc3", "version": "1.37.1-do.0", "node_pools": []any{}},
			running: map[string]any{"id": "id-1", "name": "main", "region": "nyc3", "version": "1.36.2-do.0", "node_pools": []any{},
				"status": map[string]any{"state": "running"}},
			want: `POST /v2/kubernetes/clusters/id-1/upgrade {"version":"1.37.1-do.0"}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newAPIHarness(t, tt.kind, tt.spec, func(string, map[string]any) any {
				return map[string]any{tt.envelope: tt.running}
			})
			h.managedBefore("id-1")
			for range 3 {
				if writes, ready, message := h.sync(); len(writes) != 0 || ready != "False" {
					t.Errorf("without opt-in: writes %q, Ready=%s (%s)", writes, ready, message)
				}
			}
			h.set(true, tt.optIn)
			if writes, _, message := h.sync(); !slices.Equal(writes, []string{tt.want}) {
				t.Errorf("opted in: writes %q (%s), want %q", writes, message, tt.want)
			}
		})
	}
}

// An object that matches what is running is left alone, opted in or not.
func TestMatchingResourceIsLeftAlone(t *testing.T) {
	running := map[string]any{"id": "id-1", "name": "main", "engine": "pg", "region": "nyc3", "size": "db-s-1vcpu-1gb",
		"num_nodes": 1, "storage_size_mib": 61440, "status": "online"}
	h := newAPIHarness(t, "DatabaseCluster", map[string]any{
		"name": "main", "engine": "pg", "region": "nyc3", "size": "db-s-1vcpu-1gb", "num_nodes": int64(1),
		// Less than the cluster has grown to: a minimum, not a difference.
		"storage_size_mib": int64(30720),
	}, func(string, map[string]any) any { return map[string]any{"database": running} })
	h.managedBefore("id-1")
	for _, optIn := range []bool{false, true} {
		h.set(optIn, "resize_in_place")
		if writes, ready, message := h.sync(); len(writes) != 0 || ready != "True" {
			t.Errorf("resize_in_place %v: writes %q, Ready=%s (%s)", optIn, writes, ready, message)
		}
	}
}
