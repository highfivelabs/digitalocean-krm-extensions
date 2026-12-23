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

func projectEnabledServerTools(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, enabledToolSlugs)
	return nil
}

func enabledToolSlugs(fields map[string]json.RawMessage) error {
	// The API expresses the same policy as the set of enabled slugs on
	// write and a list of discovered tools with an enabled flag on read.
	var tools []struct {
		Slug    string `json:"toolSlug"`
		Enabled bool   `json:"enabled"`
	}
	if current, present := fields["enabledToolSlugs"]; present {
		// Also accept a server response that returns the write shape.
		var enabled []string
		if json.Unmarshal(current, &enabled) != nil || enabled == nil {
			return errors.New("DigitalOcean returned an invalid enabled tool list")
		}
		return nil
	}
	if json.Unmarshal(fields["tools"], &tools) != nil || tools == nil {
		return errors.New("DigitalOcean returned an invalid tool inventory")
	}
	enabled := []string{}
	for _, tool := range tools {
		if !tool.Enabled {
			continue
		}
		if tool.Slug == "" {
			return errors.New("DigitalOcean returned an enabled tool without a slug")
		}
		enabled = append(enabled, tool.Slug)
	}
	encoded, err := json.Marshal(enabled)
	if err != nil {
		return err
	}
	fields["enabledToolSlugs"] = encoded
	return nil
}
