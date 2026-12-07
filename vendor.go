// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Vendor is how the manager reaches DigitalOcean's API: one host, with a
// personal access token or an OAuth token as a bearer token.
var Vendor = &rest.Vendor{
	Name:           "digitalocean",
	DefaultBaseURL: "https://api.digitalocean.com",
	// AllowedHosts: under the "public" endpoint policy (--endpoints),
	// only the API's host.
	AllowedHosts: []string{"api.digitalocean.com"},
	// DigitalOcean allows a token 5,000 requests an hour and 250 a minute
	// (its API reference, "Rate Limit"): 1.25 a second is 4,500 an hour,
	// and the burst stays far under the minute's limit. --api-qps names
	// another.
	RateLimit:      rest.RateLimit{QPS: 1.25, Burst: 20},
	CredentialKeys: []string{"token"},
	Authorize:      func(r *http.Request, c map[string]string) { r.Header.Set("Authorization", "Bearer "+c["token"]) },
}
