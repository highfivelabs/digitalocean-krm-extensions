// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"slices"
	"testing"
)

// A changed version and region are each one call, and the second waits for
// the first to finish.
func TestDatabaseClusterUpgradesThenMigrates(t *testing.T) {
	database := map[string]any{"id": "database-id", "name": "main", "engine": "pg", "version": "16", "region": "nyc3",
		"size": "db-s-1vcpu-1gb", "num_nodes": 1, "status": "online"}
	var pending map[string]any
	reads := 0
	h := newAPIHarness(t, "DatabaseCluster", map[string]any{
		"name": "main", "engine": "pg", "version": "16", "region": "nyc3", "size": "db-s-1vcpu-1gb", "num_nodes": int64(1),
	}, func(call string, body map[string]any) any {
		start := func(status string) {
			if database["status"] != "online" {
				t.Errorf("%s while the cluster is %v", call, database["status"])
			}
			database["status"], pending, reads = status, body, 0
		}
		switch call {
		case "POST /v2/databases":
		case "PUT /v2/databases/database-id/upgrade":
			start("upgrading")
		case "PUT /v2/databases/database-id/migrate":
			start("migrating")
		case "GET /v2/databases/database-id":
			if reads++; pending != nil && reads == 5 {
				for field, value := range pending {
					database[field] = value
				}
				database["status"], pending = "online", nil
			}
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		return map[string]any{"database": database}
	})
	h.sync()
	if writes, ready, message := h.sync(); len(writes) != 0 || ready != "True" {
		t.Fatalf("created cluster: writes %v, Ready=%s (%s)", writes, ready, message)
	}
	h.set(true, "upgrade_in_place")
	h.set(true, "migrate_in_place")
	h.set("17", "version")
	h.set("sfo3", "region")
	var writes []string
	for range 20 {
		seen, _, _ := h.sync()
		writes = append(writes, seen...)
	}
	want := []string{
		`PUT /v2/databases/database-id/upgrade {"version":"17"}`,
		`PUT /v2/databases/database-id/migrate {"region":"sfo3"}`,
	}
	if !slices.Equal(writes, want) {
		t.Fatalf("writes %q, want %q", writes, want)
	}
	if _, ready, message := h.sync(); ready != "True" || database["version"] != "17" || database["region"] != "sfo3" {
		t.Fatalf("Ready=%s (%s), cluster %v", ready, message, database)
	}
}
