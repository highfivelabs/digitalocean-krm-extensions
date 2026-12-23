// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"maps"
	"testing"
)

func TestVpcBecomesDefaultAfterCreate(t *testing.T) {
	vpc := map[string]any{"id": "vpc-id", "default": false}
	h := newAPIHarness(t, "Vpc", map[string]any{"name": "main", "region": "nyc1", "default": true},
		func(call string, body map[string]any) any {
			switch call {
			case "POST /v2/vpcs":
				if _, sent := body["default"]; sent {
					t.Error("the create sent default, which it does not take")
				}
				maps.Copy(vpc, body)
			case "PATCH /v2/vpcs/vpc-id":
				maps.Copy(vpc, body)
			case "GET /v2/vpcs/vpc-id":
			default:
				t.Errorf("unexpected call %s", call)
				return nil
			}
			return map[string]any{"vpc": vpc}
		})
	for range 3 {
		h.sync()
	}
	if writes, ready, message := h.sync(); len(writes) != 0 || ready != "True" || vpc["default"] != true {
		t.Fatalf("writes %v, Ready=%s (%s), default=%v", writes, ready, message, vpc["default"])
	}
}

func TestByoipPrefixAdvertisesAndWithdraws(t *testing.T) {
	prefix := map[string]any{"uuid": "prefix-id", "advertised": false}
	h := newAPIHarness(t, "ByoipPrefix", map[string]any{
		"prefix": "203.0.113.0/24", "region": "nyc3", "signature": "signed", "advertise": true,
	}, func(call string, body map[string]any) any {
		switch call {
		case "POST /v2/byoip_prefixes":
			if _, sent := body["advertise"]; sent {
				t.Error("the create sent advertise, which it does not take")
			}
			prefix["prefix"], prefix["region"] = body["prefix"], body["region"]
			return map[string]any{"uuid": "prefix-id", "region": "nyc3", "status": "active"}
		case "PATCH /v2/byoip_prefixes/prefix-id":
			if len(body) != 1 {
				t.Errorf("update sent %v, want advertise alone", body)
			}
			prefix["advertised"] = body["advertise"]
		case "GET /v2/byoip_prefixes/prefix-id":
		default:
			t.Errorf("unexpected call %s", call)
			return nil
		}
		return map[string]any{"byoip_prefix": prefix}
	})
	for range 3 {
		h.sync()
	}
	if writes, ready, message := h.sync(); len(writes) != 0 || ready != "True" || prefix["advertised"] != true {
		t.Fatalf("writes %v, Ready=%s (%s), advertised=%v", writes, ready, message, prefix["advertised"])
	}
	h.set(false, "advertise")
	h.sync()
	if writes, ready, _ := h.sync(); len(writes) != 0 || ready != "True" || prefix["advertised"] != false {
		t.Fatalf("withdraw: writes %v, Ready=%s, advertised=%v", writes, ready, prefix["advertised"])
	}
}
