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
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func TestKubernetesClusterUpgrade(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "KubernetesCluster" })
	if index < 0 {
		t.Fatal("missing KubernetesCluster descriptor")
	}
	kind := &file.Kinds[index]
	r := &reconciler.Reconciler{Kind: kind}
	const oldVersion, newVersion = "1.36.1-do.0", "1.36.2-do.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet && req.URL.Path == "/v2/kubernetes/clusters/cluster-id" {
			if req.Header.Get("Authorization") == "Bearer missing" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"kubernetes_cluster": map[string]string{"version": oldVersion}})
			return
		}
		if req.Method != http.MethodPost || req.URL.Path != "/v2/kubernetes/clusters/cluster-id/upgrade" {
			t.Errorf("unexpected API call %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var sent map[string]any
		if err := json.NewDecoder(req.Body).Decode(&sent); err != nil || len(sent) != 1 || sent["version"] != newVersion {
			t.Errorf("upgrade request = %v, %v", sent, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	api := rest.New(Vendor, server.URL, map[string]string{"token": "fake"})

	for _, tt := range []struct {
		name, id, version, current, state string
		send                              bool
	}{
		{name: "pinned upgrade", id: "cluster-id", version: newVersion, current: oldVersion, state: "running", send: true},
		{name: "upgrade in progress", id: "cluster-id", version: newVersion, current: oldVersion, state: "upgrading"},
		{name: "already upgraded", id: "cluster-id", version: newVersion, current: newVersion, state: "running"},
		{name: "latest on existing cluster", id: "cluster-id", version: "latest", current: oldVersion, state: "running"},
		{name: "minor alias on existing cluster", id: "cluster-id", version: "1.36", current: oldVersion, state: "running"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			params := map[string]string{kind.ID.Param: tt.id}
			want := map[string]any{"version": tt.version, "name": "example-cluster", "upgrade_in_place": true}
			for _, hook := range Hooks[kind.Kind] {
				if err := hook(t.Context(), api, kind, params, want); err != nil {
					t.Fatal(err)
				}
			}
			current := map[string]any{"version": tt.current, "status": map[string]any{"state": tt.state}}
			sent, err := r.Act(t.Context(), api, params, want, current)
			if err != nil || sent != tt.send {
				t.Fatalf("sent = %t, err = %v, want sent = %t", sent, err, tt.send)
			}
		})
	}
	for _, alias := range []string{"1.37", "1.3"} {
		body := map[string]any{"version": alias}
		if err := resolveKubernetesVersionAlias(t.Context(), api, kind, map[string]string{kind.ID.Param: "cluster-id"}, body); err == nil {
			t.Errorf("alias %q for another minor was taken as the running version", alias)
		}
	}
	missingAPI := rest.New(Vendor, server.URL, map[string]string{"token": "missing"})
	for _, id := range []string{"", "cluster-id"} {
		body := map[string]any{"version": "latest"}
		for _, hook := range Hooks[kind.Kind] {
			if err := hook(t.Context(), missingAPI, kind, map[string]string{kind.ID.Param: id}, body); err != nil {
				t.Fatal(err)
			}
		}
		if body["version"] != "latest" {
			t.Fatalf("create or recreate lost version alias for ID %q", id)
		}
	}
}
