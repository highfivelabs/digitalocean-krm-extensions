// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"testing"
)

func TestEnabledToolSlugsUsesVendorInventory(t *testing.T) {
	fields := map[string]json.RawMessage{
		"tools": json.RawMessage(`[
			{"toolSlug":"inventory_read","enabled":true},
			{"toolSlug":"inventory_write","enabled":false}
		]`),
	}
	if err := enabledToolSlugs(fields); err != nil {
		t.Fatal(err)
	}
	if got := string(fields["enabledToolSlugs"]); got != `["inventory_read"]` {
		t.Fatalf("unexpected enabled tool list: %s", got)
	}
	invalid := map[string]json.RawMessage{"tools": json.RawMessage(`[{"enabled":true}]`)}
	if err := enabledToolSlugs(invalid); err == nil {
		t.Fatal("an incomplete inventory must not become a replacement policy")
	}
}
