// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func prepareSecuritySecret(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	if raw, present := body["values"]; present {
		text, ok := raw.(string)
		encoded, err := canonicalSecretValues([]byte(text))
		if !ok || err != nil || string(encoded) == "{}" {
			return errors.New("secretRefs.values must contain a nonempty JSON object of string values")
		}
		body["values"] = string(encoded)
	}
	client := *api.HTTP
	redacted := redactedErrorTransport{next: client.Transport}
	if body["values"] == nil {
		redacted.refuseWrite = "set secret values through secretRefs.values to write this secret"
	}
	client.Transport = securitySecretTransport{
		next: redacted,
		max:  api.Policy.MaxResponse(),
	}
	api.HTTP = &client
	return nil
}

func canonicalSecretValues(raw []byte) ([]byte, error) {
	var values map[string]*string
	if err := json.Unmarshal(raw, &values); err != nil || values == nil {
		return nil, errors.New("invalid DigitalOcean secret values")
	}
	for _, value := range values {
		if value == nil {
			return nil, errors.New("DigitalOcean secret values must be strings")
		}
	}
	return json.Marshal(values)
}

type securitySecretTransport struct {
	next http.RoundTripper
	max  int64
}

func (t securitySecretTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// The controller compares and exports one JSON string. Converting at
	// the HTTP boundary keeps map comparison exact and API payloads objects.
	if req.Method == http.MethodPost || req.Method == http.MethodPut {
		payload, err := rewriteSecretValues(req.Body, req.ContentLength, func(raw json.RawMessage) (json.RawMessage, error) {
			var encoded string
			if err := json.Unmarshal(raw, &encoded); err != nil {
				return nil, errors.New("invalid prepared secret values")
			}
			return canonicalSecretValues([]byte(encoded))
		})
		if err != nil {
			return nil, err
		}
		req = req.Clone(req.Context())
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(payload)), nil }
		req.Body, _ = req.GetBody()
		req.ContentLength = int64(len(payload))
	}
	resp, err := t.next.RoundTrip(req)
	if err != nil || req.Method != http.MethodGet || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	payload, err := rewriteSecretValues(resp.Body, t.max, func(raw json.RawMessage) (json.RawMessage, error) {
		encoded, err := canonicalSecretValues(raw)
		if err != nil {
			return nil, err
		}
		return json.Marshal(string(encoded))
	})
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(payload))
	resp.ContentLength = int64(len(payload))
	resp.Header.Del("Content-Length")
	return resp, nil
}

func rewriteSecretValues(body io.ReadCloser, max int64, convert func(json.RawMessage) (json.RawMessage, error)) ([]byte, error) {
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > max {
		return nil, rest.ErrResponseTooLarge
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil, errors.New("invalid DigitalOcean secret payload")
	}
	if value, exists := fields["values"]; exists {
		fields["values"], err = convert(value)
		if err != nil {
			return nil, err
		}
		return json.Marshal(fields)
	}
	return raw, nil
}
