// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import "testing"

func TestSameDashboardJSON(t *testing.T) {
	for _, tt := range []struct {
		name, desired, observed string
		want                    bool
	}{
		{name: "formatting and key order", desired: `{ "duration": "1h", "visible": true }`, observed: `{"visible":true,"duration":"1h"}`, want: true},
		{name: "different panels", desired: `{"panels":[1,2]}`, observed: `{"panels":[2,1]}`},
		{name: "different large numbers", desired: `{"value":9007199254740992}`, observed: `{"value":9007199254740993}`},
		{name: "invalid observed value", desired: `{}`, observed: "not JSON"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameDashboardJSON(tt.desired, tt.observed); got != tt.want {
				t.Fatalf("same dashboard = %t, want %t", got, tt.want)
			}
		})
	}
}
