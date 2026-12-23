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

// A prefix's update takes advertise, and a read answers it as advertised.
func projectAdvertisedPrefix(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, advertisedPrefix)
	return nil
}

func advertisedPrefix(fields map[string]json.RawMessage) error {
	raw, set := fields["byoip_prefix"]
	if !set {
		return nil // Not one prefix's read.
	}
	var prefix map[string]json.RawMessage
	if json.Unmarshal(raw, &prefix) != nil || prefix == nil {
		return errors.New("DigitalOcean returned an invalid BYOIP prefix")
	}
	if advertised, set := prefix["advertised"]; set {
		prefix["advertise"] = advertised
	}
	var err error
	fields["byoip_prefix"], err = json.Marshal(prefix)
	return err
}
