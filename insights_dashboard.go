// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// DigitalOcean transports dashboard JSON as a string. Retain the observed
// version of an equivalent document so formatting alone does not cause drift.
func normalizeInsightsDashboard(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
	desired, _ := body["spec"].(string)
	if params[kind.ID.Param] == "" || !json.Valid([]byte(desired)) {
		return nil
	}
	path, err := rest.Expand(kind.Read.Path, params)
	if err != nil {
		return err
	}
	response, err := api.DoWith(ctx, kind.Read.Method, path, nil, nil)
	if errors.Is(err, rest.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read dashboard spec: %w", err)
	}
	observed, _ := descriptor.Dig(response, kind.Envelope+"/spec").(string)
	if desired != observed && sameDashboardJSON(desired, observed) {
		body["spec"] = observed
	}
	return nil
}

func sameDashboardJSON(desired, observed string) bool {
	if !json.Valid([]byte(observed)) {
		return false
	}
	parse := func(text string) (any, error) {
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.UseNumber()
		var value any
		err := decoder.Decode(&value)
		return value, err
	}
	want, wantErr := parse(desired)
	got, gotErr := parse(observed)
	return wantErr == nil && gotErr == nil && reflect.DeepEqual(want, got)
}
