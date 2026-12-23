// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// changeInPlaceOnlyIf holds back a change to a running resource that costs
// money or cannot be undone, until its object sets the spec field optIn to
// true. The fields may differ because the manifest was edited, or because
// the resource was changed outside Kubernetes long ago: only a person knows
// which, so report the difference instead of applying it. The kind's action
// calls name optIn in their when as well.
func changeInPlaceOnlyIf(optIn string, fields ...string) reconciler.Hook {
	return func(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
		if params[kind.ID.Param] == "" || body[optIn] == true {
			return nil
		}
		path, err := rest.Expand(kind.Read.Path, params)
		if err != nil {
			return err
		}
		response, err := api.DoWith(ctx, http.MethodGet, path, nil, nil)
		if errors.Is(err, rest.ErrNotFound) {
			return nil // A replacement is created as the spec says.
		}
		if err != nil {
			return fmt.Errorf("read the running %s: %w", kind.Kind, err)
		}
		running, _ := descriptor.Dig(response, kind.Envelope).(map[string]any)
		if kind.Settle != nil && !descriptor.SettleIn(kind.Settle.Ready, kind.Settle.StatusOf(running)) {
			return nil // Still being made or changed: nothing is sent, and it is not Ready.
		}
		for _, field := range fields {
			want, set := body[field]
			have, known := running[field]
			if set && known && descriptor.Text(want) != descriptor.Text(have) {
				return fmt.Errorf("spec.%s is %s and the running %s has %s: set spec.%s to true to change it in place, or set spec.%s to the running value",
					field, descriptor.Text(want), kind.Kind, descriptor.Text(have), optIn, field)
			}
		}
		return nil
	}
}
