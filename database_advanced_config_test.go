// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func TestAdvancedDatabaseConfigDiff(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind, field string
	}{
		{kind: "DatabaseAdvancedMysqlConfig", field: "mysql_parameters"},
		{kind: "DatabaseAdvancedPostgresqlConfig", field: "pg_parameters"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == tc.kind })
			if index < 0 || len(Hooks[tc.kind]) != 1 {
				t.Fatal("missing generated kind or parameter hook")
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.Path != "/v2/databases/managed-db/config" {
					t.Errorf("unexpected call %s %s", req.Method, req.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"config": map[string]any{
					tc.field: []map[string]any{
						{"name": "unchanged", "value": "64", "default_value": "32"},
						{"name": "changed", "value": "32"},
						{"name": "unmanaged", "value": "16"},
					},
				}})
			}))
			defer server.Close()
			kind := &file.Kinds[index]
			api := rest.New(Vendor, server.URL, map[string]string{"token": "fake"})
			for _, tt := range []struct {
				name    string
				request map[string]any
				want    map[string]any
			}{
				{name: "only changed parameters", request: map[string]any{"unchanged": "64", "changed": "128"}, want: map[string]any{"changed": "128"}},
				{name: "already configured", request: map[string]any{"unchanged": "64"}},
			} {
				t.Run(tt.name, func(t *testing.T) {
					body := map[string]any{tc.field: tt.request}
					if err := Hooks[tc.kind][0](t.Context(), api, kind, map[string]string{"database_cluster_uuid": "managed-db"}, body); err != nil {
						t.Fatal(err)
					}
					got, _ := body[tc.field].(map[string]any)
					if !maps.Equal(got, tt.want) {
						t.Fatalf("patch fields = %v, want %v", got, tt.want)
					}
				})
			}
		})
	}
}
