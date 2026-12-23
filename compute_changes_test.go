// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"slices"
	"strings"
	"testing"
)

// settled runs syncs until one writes nothing, and returns the writes.
func settled(t *testing.T, h *apiHarness) []string {
	t.Helper()
	var all []string
	for range 6 {
		writes, ready, message := h.sync()
		if len(writes) == 0 {
			if ready != "True" {
				t.Fatalf("nothing left to write, Ready=%s (%s)", ready, message)
			}
			return all
		}
		all = append(all, writes...)
	}
	t.Fatalf("still writing: %q", all)
	return nil
}

func TestDropletBackupsAndIPv6InPlace(t *testing.T) {
	features := []any{}
	droplet := func() map[string]any {
		return map[string]any{"droplet": map[string]any{"id": 7, "name": "web", "status": "off", "features": features,
			"size": map[string]any{"slug": "s-1vcpu-1gb"}, "image": map[string]any{"slug": "ubuntu"}}}
	}
	h := newAPIHarness(t, "Droplet", map[string]any{
		"name": "web", "size": "s-1vcpu-1gb", "image": "ubuntu", "backups": false,
	}, func(call string, body map[string]any) any {
		switch call {
		case "POST /v2/droplets", "GET /v2/droplets/7":
			return droplet()
		case "POST /v2/droplets/7/actions":
			switch body["type"] {
			case "enable_backups":
				features = append(features, "backups")
			case "disable_backups":
				features = slices.DeleteFunc(features, func(f any) bool { return f == "backups" })
			case "enable_ipv6":
				features = append(features, "ipv6")
			default:
				t.Errorf("unexpected action %v", body)
			}
			return map[string]any{"action": map[string]any{"id": 1, "status": "completed"}}
		case "GET /v2/actions/1":
			return map[string]any{"action": map[string]any{"id": 1, "status": "completed"}}
		}
		t.Errorf("unexpected call %s", call)
		return nil
	})
	// A Droplet that is powered off is ready too.
	if writes := settled(t, h); len(writes) != 1 {
		t.Fatalf("create: %q", writes)
	}
	h.set(true, "change_features_in_place")
	h.set(true, "backups")
	h.set(true, "ipv6")
	h.set(map[string]any{"plan": "daily"}, "backup_policy")
	want := []string{
		`POST /v2/droplets/7/actions {"backup_policy":{"plan":"daily"},"type":"enable_backups"}`,
		`POST /v2/droplets/7/actions {"type":"enable_ipv6"}`,
	}
	if writes := settled(t, h); !slices.Equal(writes, want) {
		t.Fatalf("enable: %q, want %q", writes, want)
	}
	h.set(map[string]any{"plan": "weekly"}, "backup_policy")
	if writes, ready, message := h.sync(); len(writes) != 0 || ready != "False" {
		t.Fatalf("policy alone: writes %q, Ready=%s (%s)", writes, ready, message)
	}
	h.set(false, "backups")
	want = []string{`POST /v2/droplets/7/actions {"type":"disable_backups"}`}
	if writes := settled(t, h); !slices.Equal(writes, want) {
		t.Fatalf("disable: %q, want %q", writes, want)
	}
}

// IPv6 cannot be turned off, so the opt-in must not make the object Ready.
func TestDropletIPv6CannotBeTurnedOff(t *testing.T) {
	for _, optIn := range []bool{false, true} {
		features := []any{}
		h := newAPIHarness(t, "Droplet", map[string]any{
			"name": "web", "size": "s-1vcpu-1gb", "image": "ubuntu", "ipv6": false, "change_features_in_place": optIn,
		}, func(string, map[string]any) any {
			return map[string]any{"droplet": map[string]any{"id": 7, "name": "web", "status": "active", "features": features,
				"size": map[string]any{"slug": "s-1vcpu-1gb"}, "image": map[string]any{"slug": "ubuntu"}}}
		})
		settled(t, h)
		features = append(features, "ipv6") // Turned on outside Kubernetes.
		writes, ready, message := h.sync()
		if len(writes) != 0 || ready != "False" || !strings.Contains(message, "cannot turn off") {
			t.Errorf("opt-in %v: writes %q, Ready=%s (%s)", optIn, writes, ready, message)
		}
		h.set(true, "ipv6")
		if writes := settled(t, h); len(writes) != 0 {
			t.Errorf("opt-in %v: matching spec wrote %q", optIn, writes)
		}
	}
}

func TestNfsResizesAndChangesTierInPlace(t *testing.T) {
	share := map[string]any{"id": "share-id", "name": "data", "region": "atl1", "size_gib": 50,
		"performance_tier": "standard", "status": "ACTIVE", "vpc_ids": []any{"vpc-id"}}
	h := newAPIHarness(t, "Nfs", map[string]any{
		"name": "data", "region": "atl1", "size_gib": int64(50), "performance_tier": "standard", "vpc_ids": []any{"vpc-id"},
	}, func(call string, body map[string]any) any {
		switch call {
		case "POST /v2/nfs", "GET /v2/nfs/share-id":
		case "POST /v2/nfs/share-id/actions":
			params, _ := body["params"].(map[string]any)
			for field, value := range params {
				share[field] = value
			}
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		return map[string]any{"share": share}
	})
	settled(t, h)
	h.set(true, "resize_in_place")
	h.set(int64(100), "size_gib")
	h.set("high", "performance_tier")
	want := []string{
		`POST /v2/nfs/share-id/actions {"params":{"size_gib":100},"region":"atl1","type":"resize"}`,
		`POST /v2/nfs/share-id/actions {"params":{"performance_tier":"high"},"region":"atl1","type":"switch_performance_tier"}`,
	}
	if writes := settled(t, h); !slices.Equal(writes, want) {
		t.Fatalf("writes %q, want %q", writes, want)
	}
}

func TestContainerRegistrySubscriptionTier(t *testing.T) {
	tier := "starter"
	h := newAPIHarness(t, "ContainerRegistrySubscription", map[string]any{"tier_slug": "basic"},
		func(call string, body map[string]any) any {
			switch call {
			case "GET /v2/registries/subscription":
			case "POST /v2/registries/subscription":
				tier, _ = body["tier_slug"].(string)
			default:
				t.Errorf("unexpected call %s", call)
				return nil
			}
			return map[string]any{"subscription": map[string]any{"tier": map[string]any{"slug": tier, "name": "Tier"}}}
		})
	want := []string{`POST /v2/registries/subscription {"tier_slug":"basic"}`}
	if writes := settled(t, h); !slices.Equal(writes, want) {
		t.Fatalf("writes %q, want %q", writes, want)
	}
}
