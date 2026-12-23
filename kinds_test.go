// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"maps"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/kindtest"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Every kind, against the fake API built from types.yaml: create, update,
// drift repair, delete. It proves the descriptors and the controller agree;
// it does not prove DigitalOcean's API behaves as the descriptors say.
func TestEveryKindOnFake(t *testing.T) {
	kindtest.EveryKind(t, Types, Vendor, optedIn())
}

// optedIn is Hooks with every DatabaseCluster opted in to every change:
// the generic test changes its region, and its fake API would keep the opt-in
// field, which is not DigitalOcean's, if the sample set it.
// TestExistingResourcesChangeOnlyByOptIn covers the default.
func optedIn() map[string][]reconciler.Hook {
	hooks := maps.Clone(Hooks)
	hooks["DatabaseCluster"] = append([]reconciler.Hook{
		func(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
			body["resize_in_place"], body["upgrade_in_place"], body["migrate_in_place"] = true, true, true
			return nil
		},
	}, hooks["DatabaseCluster"]...)
	return hooks
}
