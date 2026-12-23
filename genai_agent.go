// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// An agent's writes take allowed_domains, agent_log_insights_enabled and
// visibility at the top of their bodies, and a read answers them in chatbot,
// logging_config and deployment. Copy them to where the spec has them, so a
// change made outside Kubernetes is seen.
func projectAgentSettings(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, agentSettings)
	return nil
}

func agentSettings(fields map[string]json.RawMessage) error {
	if _, set := fields["agent"]; !set {
		return nil // Not one agent's read.
	}
	var agent map[string]json.RawMessage
	if json.Unmarshal(fields["agent"], &agent) != nil || agent == nil {
		return errors.New("DigitalOcean returned an invalid agent")
	}
	for _, from := range []struct{ object, field, as, unset string }{
		{"chatbot", "allowed_domains", "allowed_domains", `[]`},
		{"logging_config", "insights_enabled", "agent_log_insights_enabled", `false`},
		{"deployment", "visibility", "visibility", ""},
	} {
		var object map[string]json.RawMessage
		if raw, set := agent[from.object]; set && json.Unmarshal(raw, &object) != nil {
			return errors.New("DigitalOcean returned invalid agent settings")
		}
		if value, set := object[from.field]; set {
			agent[from.as] = value
		} else if from.unset != "" {
			agent[from.as] = json.RawMessage(from.unset) // Left out: not set.
		}
	}
	var err error
	fields["agent"], err = json.Marshal(agent)
	return err
}

// The API moves the listed agents into a workspace and removes none: an
// agent leaves by moving to another. So the agents compared are those of the
// spec's that are in the workspace, and one the spec does not name is left
// where it is.
func projectWorkspaceAgents(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	wanted := map[string]bool{}
	list, _ := body["agent_uuids"].([]any)
	for _, uuid := range list {
		if text, ok := uuid.(string); ok {
			wanted[text] = true
		}
	}
	projectAPIReads(api, func(fields map[string]json.RawMessage) error {
		return workspaceAgents(fields, wanted)
	})
	return nil
}

func workspaceAgents(fields map[string]json.RawMessage, wanted map[string]bool) error {
	if _, written := fields["agent_uuids"]; written {
		return nil // The write's own shape.
	}
	var agents []struct {
		UUID string `json:"uuid"`
	}
	if raw, set := fields["agents"]; set && json.Unmarshal(raw, &agents) != nil {
		return errors.New("DigitalOcean returned an invalid agent list")
	}
	present := []string{}
	for _, agent := range agents {
		if wanted[agent.UUID] {
			present = append(present, agent.UUID)
		}
	}
	encoded, err := json.Marshal(present)
	if err != nil {
		return err
	}
	fields["agent_uuids"] = encoded
	// The list repeats each agent whole, API keys included: keep none of it.
	delete(fields, "agents")
	return nil
}
