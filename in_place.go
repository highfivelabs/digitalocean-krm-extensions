// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// optIns is the spec field that opts in to changing each field in place.
type optIns map[string]string

// changeInPlaceOnlyIf holds back a change to a running resource that costs
// money or cannot be undone, until its object sets the field's opt-in to
// true. The fields may differ because the manifest was edited, or because
// the resource was changed outside Kubernetes long ago: only a person knows
// which, so report the difference instead of applying it. The kind's action
// calls name the opt-in in their when as well.
func changeInPlaceOnlyIf(needs optIns) reconciler.Hook {
	return func(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
		guarded := slices.DeleteFunc(slices.Sorted(maps.Keys(needs)), func(field string) bool {
			return body[field] == nil || body[needs[field]] == true
		})
		if params[kind.ID.Param] == "" || len(guarded) == 0 {
			return nil // Nothing to compare: save the read.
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
		for _, field := range guarded {
			optIn, want := needs[field], body[field]
			have, known := running[field]
			if known && descriptor.Text(want) != descriptor.Text(have) {
				return fmt.Errorf("spec.%s is %s and the running %s has %s: set spec.%s to true to change it in place, or set spec.%s to the running value",
					field, descriptor.Text(want), kind.Kind, descriptor.Text(have), optIn, field)
			}
		}
		return nil
	}
}

// refuseIPv6Off reports a Droplet whose spec turns IPv6 off while it runs
// with it. The API has no call for that, so the opt-in cannot help: without
// this, an object that sets the opt-in would be Ready with IPv6 still on.
func refuseIPv6Off(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
	if params[kind.ID.Param] == "" || body["ipv6"] != false {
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
	if running, _ := descriptor.Dig(response, kind.Envelope).(map[string]any); running["ipv6"] == true {
		return errors.New("spec.ipv6 is false and the running Droplet has IPv6, which DigitalOcean cannot turn off: set spec.ipv6 to true, or remove it")
	}
	return nil
}
