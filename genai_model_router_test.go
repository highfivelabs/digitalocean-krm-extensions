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
)

func TestAgentModelRouterComparesFallbackOrder(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "AgentModelRouter" })
	if i == -1 {
		t.Fatal("missing AgentModelRouter descriptor")
	}
	kind := &file.Kinds[i]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model_router":{"uuid":"fake","config":{"fallback_models":["primary","secondary"],"policies":[]}}}`))
	}))
	defer server.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := jsonProjectionTransport{next: http.DefaultTransport, max: 4096, project: projectModelRouterConfig}
	res, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var envelope map[string]map[string]any
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	observed := envelope["model_router"]
	skip := kind.IsWriteOnly
	desired := map[string]any{"fallback_models": []any{"primary", "secondary"}, "policies": []any{}}
	if drift := reconciler.Drift(desired, observed, skip); drift != "" {
		t.Fatalf("unchanged settings showed drift in %s", drift)
	}
	desired["fallback_models"] = []any{"secondary", "primary"}
	if drift := reconciler.Drift(desired, observed, skip); drift == "" {
		t.Fatal("reordering the fallbacks should trigger reconciliation")
	}
}
