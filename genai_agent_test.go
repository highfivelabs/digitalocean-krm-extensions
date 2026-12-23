// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"maps"
	"testing"
)

// The settings only an agent's update takes are left out of its create, sent
// by a later sync, and then compared where a read answers them.
func TestAgentSettingsFollowCreate(t *testing.T) {
	agent := map[string]any{"uuid": "agent-id", "chatbot": map[string]any{}, "logging_config": map[string]any{}}
	deployment := map[string]any{"visibility": "VISIBILITY_DISABLED"}
	h := newAPIHarness(t, "Agent", map[string]any{
		"name":                       "support",
		"temperature":                0.5,
		"allowed_domains":            []any{"https://example.com"},
		"agent_log_insights_enabled": true,
		"visibility":                 "VISIBILITY_PRIVATE",
	}, func(call string, body map[string]any) any {
		switch call {
		case "POST /v2/gen-ai/agents":
			if len(body) != 1 || body["name"] != "support" {
				t.Errorf("create sent %v, want the name alone", body)
			}
			maps.Copy(agent, body)
		case "PUT /v2/gen-ai/agents/agent-id":
			if _, sent := body["visibility"]; sent {
				t.Error("the update sent the visibility, which has its own call")
			}
			for field, value := range body {
				switch field {
				case "allowed_domains":
					agent["chatbot"] = map[string]any{"allowed_domains": value}
				case "agent_log_insights_enabled":
					agent["logging_config"] = map[string]any{"insights_enabled": value}
				default:
					agent[field] = value
				}
			}
		case "PUT /v2/gen-ai/agents/agent-id/deployment_visibility":
			deployment["visibility"] = body["visibility"]
		case "GET /v2/gen-ai/agents/agent-id":
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		agent["deployment"] = deployment
		return map[string]any{"agent": agent}
	})
	for range 4 {
		h.sync()
	}
	writes, ready, message := h.sync()
	if len(writes) != 0 || ready != "True" {
		t.Fatalf("settled agent: writes %v, Ready=%s (%s)", writes, ready, message)
	}
	if agent["temperature"] != 0.5 || deployment["visibility"] != "VISIBILITY_PRIVATE" {
		t.Fatalf("settings not applied: %v, %v", agent, deployment)
	}
	// A change made outside Kubernetes, seen where the API answers it.
	agent["chatbot"] = map[string]any{"allowed_domains": []any{"https://other.example.com"}}
	if writes, _, _ := h.sync(); len(writes) != 1 {
		t.Fatalf("drifted domains: writes %v, want one", writes)
	}
}

// A workspace may hold agents the object does not name: they are left alone,
// and are no reason to write.
func TestAgentWorkspaceMembershipLeavesOtherAgents(t *testing.T) {
	members := []any{map[string]any{"uuid": "other", "api_keys": []any{map[string]any{"api_key": "hidden"}}}}
	h := newAPIHarness(t, "AgentWorkspaceMembership", map[string]any{
		"workspace_uuid": "workspace-id", "agent_uuids": []any{"mine"},
	}, func(call string, _ map[string]any) any {
		switch call {
		case "PUT /v2/gen-ai/workspaces/workspace-id/agents":
			members = append(members, map[string]any{"uuid": "mine"})
		case "GET /v2/gen-ai/workspaces/workspace-id/agents":
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		return map[string]any{"agents": members}
	})
	if writes, _, message := h.sync(); len(writes) != 1 {
		t.Fatalf("first sync: writes %v, want one (%s)", writes, message)
	}
	writes, ready, message := h.sync()
	if len(writes) != 0 || ready != "True" {
		t.Fatalf("settled: writes %v, Ready=%s (%s)", writes, ready, message)
	}
	status, _ := h.object.Object["status"].(map[string]any)
	observed, _ := status["atProvider"].(map[string]any)
	if _, kept := observed["agents"]; kept {
		t.Error("the status keeps the agents, whose API keys the list repeats")
	}
}
