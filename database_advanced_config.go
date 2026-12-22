// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"fmt"
	"maps"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Advanced Editions write a map of strings and return an array of parameter
// records. Keep changed keys in the PATCH body and leave other settings alone.
func advancedDatabaseChanges(field string) reconciler.Hook {
	return func(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
		desired, _ := body[field].(map[string]any)
		if len(desired) == 0 {
			delete(body, field)
			return nil
		}
		path, err := rest.Expand(kind.Read.Path, params)
		if err != nil {
			return err
		}
		response, err := api.DoWith(ctx, kind.Read.Method, path, nil, nil)
		if err != nil {
			return fmt.Errorf("read existing database parameters: %w", err)
		}
		observed := descriptor.Dig(response, kind.Envelope+"/"+field)
		var changed map[string]any
		switch current := observed.(type) {
		case nil, map[string]any:
			// An absent field has no values to compare. The runtime already
			// compares maps when returned in the same form as the request.
			return nil
		case []any:
			changed = maps.Clone(desired)
			for _, item := range current {
				parameter, _ := item.(map[string]any)
				name, _ := parameter["name"].(string)
				value, ok := parameter["value"].(string)
				if ok && changed[name] == value {
					delete(changed, name)
				}
			}
		default:
			return fmt.Errorf("unexpected format for database parameter field %q", field)
		}
		if len(changed) == 0 {
			delete(body, field)
		} else {
			body[field] = changed
		}
		return nil
	}
}
