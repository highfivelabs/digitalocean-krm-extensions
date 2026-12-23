// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The signing secret goes to the Secret the object names, and nowhere else.
func TestHarnessTriggerKeepsWebhookSecret(t *testing.T) {
	trigger := map[string]any{"trigger_id": "trigger-id", "kind": "webhook", "name": "review", "status": "active",
		"session_mode": "reuse", "bound_session_id": "session-id", "prompt_template": "Review.", "output": map[string]any{"mode": "slack", "slack_configured": true}}
	h := newAPIHarness(t, "HarnessTrigger", map[string]any{
		"kind": "webhook", "name": "review", "session_mode": "reuse", "bound_session_id": "session-id",
		"prompt_template": "Review.", "output": map[string]any{"mode": "slack"}, "status": "paused",
		"secretRefs":     map[string]any{"output.slack.webhook_url": map[string]any{"name": "credentials", "key": "token"}},
		"writeSecretRef": map[string]any{"name": "review-webhook"},
	}, func(call string, body map[string]any) any {
		switch call {
		case "POST /v2/harness-runtime/triggers":
			if _, sent := body["status"]; sent {
				t.Error("the create sent status, which it does not take")
			}
			output, _ := body["output"].(map[string]any)
			if slack, _ := output["slack"].(map[string]any); slack["webhook_url"] != "fake" {
				t.Errorf("the create sent output %v, want the Secret's Slack URL", output)
			}
			return map[string]any{"trigger": trigger, "webhook_secret": "signing-value"}
		case "PATCH /v2/harness-runtime/triggers/trigger-id":
			for _, fixed := range []string{"kind", "session_mode", "webhook"} {
				if _, sent := body[fixed]; sent {
					t.Errorf("the update sent %s, which cannot change", fixed)
				}
			}
			trigger["status"] = body["status"]
		case "GET /v2/harness-runtime/triggers/trigger-id":
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		return map[string]any{"trigger": trigger}
	})
	settled(t, h)
	if trigger["status"] != "paused" {
		t.Errorf("trigger is %v, want paused", trigger["status"])
	}
	var secret corev1.Secret
	if err := h.client.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "review-webhook"}, &secret); err != nil {
		t.Fatal(err)
	}
	if string(secret.Data["webhook_secret"]) != "signing-value" {
		t.Errorf("Secret holds %q", secret.Data)
	}
	object, err := json.Marshal(h.object.Object)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(object), "signing-value") {
		t.Error("the object holds the signing secret")
	}
}

func TestInsightsResourceSignals(t *testing.T) {
	signals := map[string]any{}
	h := newAPIHarness(t, "InsightsResourceSignals", map[string]any{
		"resource_urn": "do:droplet:7", "metrics": true, "logs": false,
	}, func(call string, body map[string]any) any {
		switch call {
		case "GET /v2/insights/resources/do:droplet:7":
			if len(signals) == 0 {
				return nil // Nothing recorded yet.
			}
		case "PUT /v2/insights/resources/do:droplet:7/signals":
			for signal, on := range body {
				signals[signal] = map[string]any{"enabled": on}
			}
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		return map[string]any{"resource": signals}
	})
	if writes := settled(t, h); len(writes) != 1 {
		t.Fatalf("first: %q", writes)
	}
	signals["metrics"] = map[string]any{"enabled": false}
	want := []string{`PUT /v2/insights/resources/do:droplet:7/signals {"logs":false,"metrics":true}`}
	if writes := settled(t, h); !slices.Equal(writes, want) {
		t.Fatalf("drift: %q, want %q", writes, want)
	}
}
