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

type logExportHeader struct {
	Name   string  `json:"name"`
	Value  *string `json:"value,omitempty"`
	Secret bool    `json:"secret,omitempty"`
}

func prepareLogExportDestination(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	if raw, present := body["headers"]; present {
		if empty, ok := raw.([]any); ok && len(empty) == 0 {
			return nil
		}
		input, ok := raw.(string)
		var headers []logExportHeader
		dec := json.NewDecoder(strings.NewReader(input))
		dec.DisallowUnknownFields()
		if !ok || !json.Valid([]byte(input)) || dec.Decode(&headers) != nil || headers == nil {
			return errors.New("secretRefs.headers must contain a JSON array of headers")
		}
		for _, header := range headers {
			if strings.TrimSpace(header.Name) == "" {
				return errors.New("each log export header must have a name")
			}
		}
		body["headers"] = headers
	}
	return nil
}
