// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func prepareInsightsNotificationChannel(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	for _, field := range []struct{ channel, key string }{{"slack", "webhook_url"}, {"webhook", "url"}} {
		config, _ := body[field.channel].(map[string]any)
		if value, exists := config[field.key]; exists {
			raw, _ := value.(string)
			u, err := url.Parse(raw)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
				return errors.New("notification channel URLs must use HTTPS without user information")
			}
		}
	}
	config, _ := body["webhook"].(map[string]any)
	if raw, exists := config["headers"]; exists {
		text, ok := raw.(string)
		canonical, err := canonicalSecretValues([]byte(text))
		if !ok || err != nil {
			return errors.New("secretRefs.webhook.headers must contain a JSON object of string values")
		}
		var headers map[string]any
		if err := json.Unmarshal(canonical, &headers); err != nil {
			return errors.New("could not prepare notification channel headers")
		}
		config["headers"] = headers
	}
	return nil
}
