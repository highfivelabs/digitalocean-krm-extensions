// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func TestVectorDatabaseConfigAfterActivation(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "VectorDatabase" })
	if index < 0 {
		t.Fatal("missing VectorDatabase descriptor")
	}
	kind := &file.Kinds[index]
	config := map[string]any{"enable_auto_schema": false, "default_quantization": "pq"}
	spec := map[string]any{"name": "example-vector", "config": config, "tags": []any{"indexing"}}
	if sent := reconciler.OpBody(kind.Create, spec, nil, nil); sent["config"] != nil || sent["name"] != spec["name"] {
		t.Fatalf("invalid vector database create body %v", sent)
	}

	const itemPath = "/v2/vector-databases/example-db"
	responses := map[string]map[string]any{
		itemPath:           {"id": "example-db", "config": config},
		itemPath + "/tags": {"id": "example-db", "tags": []any{"indexing"}},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var sent map[string]any
		if err := json.NewDecoder(req.Body).Decode(&sent); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if want := responses[req.URL.Path]; req.Method != http.MethodPut || want == nil || !reflect.DeepEqual(sent, want) {
			t.Errorf("unexpected request %s %s with body %v", req.Method, req.URL.Path, sent)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	api := rest.New(Vendor, server.URL, map[string]string{"token": "fake"})
	r := &reconciler.Reconciler{Kind: kind}
	params := map[string]string{"id": "example-db"}
	observed := map[string]any{"name": spec["name"], "status": "creating"}
	if sent, err := r.Act(t.Context(), api, params, spec, observed); err != nil || sent {
		t.Fatalf("creating database should skip actions, sent=%t err=%v", sent, err)
	}
	observed["status"] = "active"
	if sent, err := r.Act(t.Context(), api, params, spec, observed); err != nil || !sent {
		t.Fatalf("active database should apply actions, sent=%t err=%v", sent, err)
	}
}
