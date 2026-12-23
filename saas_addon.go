// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func prepareAddonMetadata(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	raw, exists := body["metadata"]
	if !exists {
		return nil
	}
	if empty, ok := raw.([]any); ok && len(empty) == 0 {
		return nil
	}
	text, ok := raw.(string)
	var entries []struct {
		Name  string `json:"name"`
		Value any    `json:"value"`
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if !ok || !json.Valid([]byte(text)) || dec.Decode(&entries) != nil || entries == nil {
		return errors.New("secretRefs.metadata must contain a JSON array of metadata entries")
	}
	for _, entry := range entries {
		if strings.TrimSpace(entry.Name) == "" {
			return errors.New("each add-on metadata entry needs a name")
		}
		switch entry.Value.(type) {
		case bool, string:
		default:
			return errors.New("each add-on metadata value must be a boolean or string")
		}
	}
	body["metadata"] = entries
	return nil
}
