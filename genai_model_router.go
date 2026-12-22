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

func normalizeGenAIModelRouterRead(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, projectModelRouterConfig)
	return nil
}

func projectModelRouterConfig(fields map[string]json.RawMessage) error {
	var projected map[string]json.RawMessage
	if json.Unmarshal(fields["model_router"], &projected) != nil || projected == nil {
		return errors.New("DigitalOcean returned an invalid model router")
	}
	raw, present := projected["config"]
	if !present {
		return nil
	}
	var config map[string]json.RawMessage
	if json.Unmarshal(raw, &config) != nil {
		return errors.New("DigitalOcean returned invalid model router config")
	}
	for _, key := range []string{"fallback_models", "policies"} {
		if value, ok := config[key]; ok {
			projected[key] = value
		}
	}
	encoded, err := json.Marshal(projected)
	if err != nil {
		return err
	}
	fields["model_router"] = encoded
	return nil
}
