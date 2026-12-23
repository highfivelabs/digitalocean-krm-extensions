// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"maps"
	"testing"
)

func TestPrepareInsightsNotificationChannel(t *testing.T) {
	webhook := map[string]any{
		"url":     "https://notifications.example.com/events",
		"headers": `{"Authorization":"rehearsal-value"}`,
	}
	body := map[string]any{"webhook": webhook}
	if err := prepareInsightsNotificationChannel(t.Context(), nil, nil, nil, body); err != nil {
		t.Fatal(err)
	}
	headers, ok := webhook["headers"].(map[string]any)
	if !ok || !maps.Equal(headers, map[string]any{"Authorization": "rehearsal-value"}) {
		t.Fatal("the header reference did not become the API headers object")
	}
	webhook["url"] = "http://notifications.example.com/events"
	if err := prepareInsightsNotificationChannel(t.Context(), nil, nil, nil, body); err == nil {
		t.Fatal("the hook accepted a non-HTTPS webhook URL")
	}
}
