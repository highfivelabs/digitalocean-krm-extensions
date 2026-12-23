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

// A webhook trigger's create answers its signing secret once, beside the
// trigger instead of in it. Move it in, where the kind's secret outputs are
// taken from.
func projectTriggerSecret(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPICreates(api, triggerSecret)
	return nil
}

func triggerSecret(fields map[string]json.RawMessage) error {
	secret, set := fields["webhook_secret"]
	if !set {
		return nil // A cron trigger has none.
	}
	var trigger map[string]json.RawMessage
	if json.Unmarshal(fields["trigger"], &trigger) != nil || trigger == nil {
		return errors.New("DigitalOcean returned an invalid trigger")
	}
	trigger["webhook_secret"] = secret
	delete(fields, "webhook_secret")
	var err error
	fields["trigger"], err = json.Marshal(trigger)
	return err
}

// A resource's signals are written as booleans and read as objects.
func projectResourceSignals(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, resourceSignals)
	return nil
}

func resourceSignals(fields map[string]json.RawMessage) error {
	raw, set := fields["resource"]
	if !set {
		return nil
	}
	var resource map[string]json.RawMessage
	if json.Unmarshal(raw, &resource) != nil || resource == nil {
		return errors.New("DigitalOcean returned an invalid Insights resource")
	}
	for _, signal := range []string{"metrics", "logs", "traces"} {
		var state struct {
			Enabled bool `json:"enabled"`
		}
		answer, set := resource[signal]
		if set && json.Unmarshal(answer, &state) != nil {
			var written bool
			if json.Unmarshal(answer, &written) != nil {
				return errors.New("DigitalOcean returned an invalid Insights signal")
			}
			state.Enabled = written
		}
		// A signal the answer leaves out is off.
		var err error
		if resource[signal], err = json.Marshal(state.Enabled); err != nil {
			return err
		}
	}
	var err error
	fields["resource"], err = json.Marshal(resource)
	return err
}
