// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// A Droplet is created with backups and ipv6 as booleans, and a read answers
// both among its features.
func projectDropletFeatures(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, dropletFeatures)
	return nil
}

func dropletFeatures(fields map[string]json.RawMessage) error {
	raw, set := fields["droplet"]
	if !set {
		return nil // Not one Droplet's read: an action's, for one.
	}
	var droplet map[string]json.RawMessage
	if json.Unmarshal(raw, &droplet) != nil || droplet == nil {
		return errors.New("DigitalOcean returned an invalid Droplet")
	}
	listed, set := droplet["features"]
	if !set {
		return nil
	}
	var features []string
	if json.Unmarshal(listed, &features) != nil {
		return errors.New("DigitalOcean returned an invalid Droplet feature list")
	}
	var err error
	for _, feature := range []string{"backups", "ipv6"} {
		if droplet[feature], err = json.Marshal(slices.Contains(features, feature)); err != nil {
			return err
		}
	}
	fields["droplet"], err = json.Marshal(droplet)
	return err
}

// The registry subscription's write takes tier_slug, and a read answers the
// whole tier.
func projectRegistryTier(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	projectAPIReads(api, registryTier)
	return nil
}

func registryTier(fields map[string]json.RawMessage) error {
	raw, set := fields["subscription"]
	if !set {
		return nil
	}
	var subscription map[string]json.RawMessage
	if json.Unmarshal(raw, &subscription) != nil || subscription == nil {
		return errors.New("DigitalOcean returned an invalid registry subscription")
	}
	var tier struct {
		Slug json.RawMessage `json:"slug"`
	}
	if raw, set := subscription["tier"]; set && json.Unmarshal(raw, &tier) != nil {
		return errors.New("DigitalOcean returned an invalid registry tier")
	}
	if tier.Slug == nil {
		return nil
	}
	subscription["tier_slug"] = tier.Slug
	var err error
	fields["subscription"], err = json.Marshal(subscription)
	return err
}
