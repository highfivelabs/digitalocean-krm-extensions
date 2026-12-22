// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func TestDatabaseHostnameChanges(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "DatabaseHostnameConfig" })
	if index < 0 {
		t.Fatal("missing DatabaseHostnameConfig descriptor")
	}
	kind := &file.Kinds[index]
	for _, tt := range []struct {
		name, observed string
		requested      []any
		want           []any
	}{
		{name: "normalize DNS case", requested: []any{"DB.Example.com"}, want: []any{"db.example.com"}},
		{name: "already unset", observed: `{"do_settings":{}}`, requested: []any{}},
		{name: "clear an existing hostname", observed: `{"do_settings":{"service_cnames":["db.example.com"]}}`, requested: []any{}, want: []any{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if tt.observed == "" || req.Method != http.MethodGet || req.URL.Path != "/v2/databases/database-id/do_settings" {
					t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.observed))
			}))
			defer server.Close()
			api := rest.New(Vendor, server.URL, map[string]string{"token": "fake"})
			body := map[string]any{"service_cnames": tt.requested}
			if err := normalizeDatabaseServiceNames(t.Context(), api, kind, map[string]string{"database_cluster_uuid": "database-id"}, body); err != nil {
				t.Fatal(err)
			}
			got, _ := body["service_cnames"].([]any)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("hostname field = %#v, want %#v", got, tt.want)
			}
		})
	}
}
