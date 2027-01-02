// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

const (
	testAgent    = "11111111-0000-4000-8000-000000000001"
	testFunction = "22222222-0000-4000-8000-000000000001"
)

// agentFunctionHarness answers as DigitalOcean's API reference has it: a write
// of a function answers the parent agent, not the function.
func agentFunctionHarness(t *testing.T, functions *[]any) *apiHarness {
	t.Helper()
	base := "/v2/gen-ai/agents/" + testAgent
	return newAPIHarness(t, "AgentFunction", map[string]any{
		"agent_uuid": testAgent, "function_name": "lookup", "faas_name": "a/b",
		"faas_namespace": "ns", "input_schema": map[string]any{"type": "object"},
	}, func(call string, body map[string]any) any {
		switch call {
		case "GET " + base:
		case "POST " + base + "/functions":
			f := map[string]any{"uuid": testFunction, "name": body["function_name"]}
			for k, v := range body {
				if k != "function_name" {
					f[k] = v
				}
			}
			*functions = append(*functions, f)
		default:
			i := slices.IndexFunc(*functions, func(f any) bool {
				return strings.HasSuffix(call, "/functions/"+fmt.Sprint(f.(map[string]any)["uuid"]))
			})
			if i < 0 {
				return nil
			}
			if strings.HasPrefix(call, "DELETE ") {
				*functions = slices.Delete(*functions, i, i+1)
			} else {
				for k, v := range body {
					(*functions)[i].(map[string]any)[k] = v
				}
			}
		}
		return map[string]any{"agent": map[string]any{"uuid": testAgent, "name": "an-agent", "functions": *functions}}
	})
}

func statusID(h *apiHarness) string {
	id, _, _ := unstructured.NestedString(h.object.Object, "status", "id")
	return id
}

// remove deletes the object and returns the writes its finalizer sent.
func remove(t *testing.T, h *apiHarness) []string {
	t.Helper()
	if err := h.client.Delete(t.Context(), h.object); err != nil {
		t.Fatal(err)
	}
	h.writes = nil
	key := client.ObjectKeyFromObject(h.object)
	if _, err := h.run.Reconcile(t.Context(), reconcile.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	return slices.Clone(h.writes)
}

func TestAgentFunctionTakesNoIDFromTheAgent(t *testing.T) {
	var functions []any
	h := agentFunctionHarness(t, &functions)

	writes, ready, message := h.sync()
	if len(writes) != 1 || !strings.HasPrefix(writes[0], "POST ") {
		t.Fatalf("create: writes = %v, want one POST", writes)
	}
	for range 3 {
		if ready != "False" || statusID(h) != "" || !strings.Contains(message, testFunction) {
			t.Fatalf("ready = %s, id = %q, message = %q: want no ID, and the match named", ready, statusID(h), message)
		}
		if writes, ready, message = h.sync(); len(writes) != 0 {
			t.Fatalf("writes = %v, want none", writes)
		}
	}

	h.object.SetAnnotations(map[string]string{reconciler.AnnAdoptID: testFunction})
	if err := h.client.Update(t.Context(), h.object); err != nil {
		t.Fatal(err)
	}
	if _, ready, message = h.sync(); ready != "True" || statusID(h) != testFunction {
		t.Fatalf("adopt: ready = %s, id = %q, message = %q", ready, statusID(h), message)
	}
	h.set("c/d", "faas_name")
	writes, ready, _ = h.sync()
	if len(writes) != 1 || !strings.Contains(writes[0], "/functions/"+testFunction) || ready != "True" || statusID(h) != testFunction {
		t.Fatalf("update: writes = %v, ready = %s, id = %q", writes, ready, statusID(h))
	}
	if writes = remove(t, h); len(writes) != 1 || !strings.HasPrefix(writes[0], "DELETE ") || len(functions) != 0 {
		t.Fatalf("delete: writes = %v, functions left = %d", writes, len(functions))
	}
}

// An object made before the fix can hold the agent's UUID. No function has it,
// so nothing it sends reaches one.
func TestAgentFunctionWithTheAgentsUUID(t *testing.T) {
	functions := []any{map[string]any{
		"uuid": testFunction, "name": "lookup", "faas_name": "a/b",
		"faas_namespace": "ns", "input_schema": map[string]any{"type": "object"},
	}}
	h := agentFunctionHarness(t, &functions)
	if err := unstructured.SetNestedField(h.object.Object, testAgent, "status", "id"); err != nil {
		t.Fatal(err)
	}
	if err := h.client.Status().Update(t.Context(), h.object); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if writes, ready, _ := h.sync(); len(writes) != 0 || ready != "False" {
			t.Fatalf("writes = %v, ready = %s: want none, and not ready", writes, ready)
		}
	}
	for _, w := range remove(t, h) {
		if !strings.HasPrefix(w, "DELETE /v2/gen-ai/agents/"+testAgent+"/functions/"+testAgent) {
			t.Fatalf("delete sent %q", w)
		}
	}
	if len(functions) != 1 {
		t.Fatalf("functions left = %d, want 1", len(functions))
	}
}
