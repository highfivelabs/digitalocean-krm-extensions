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

func normalizeGenAIModelRouterRead(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	client := *api.HTTP
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.Transport = routerReadTransport{next: transport, max: api.Policy.MaxResponse()}
	api.HTTP = &client
	return nil
}

type routerReadTransport struct {
	next http.RoundTripper
	max  int64
}

func (t routerReadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil || req.Method != http.MethodGet || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, t.max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > t.max {
		return nil, rest.ErrResponseTooLarge
	}
	var envelope struct {
		Router map[string]json.RawMessage `json:"model_router"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Router == nil {
		return nil, errors.New("DigitalOcean returned an invalid model router")
	}
	if raw, present := envelope.Router["config"]; present {
		var config map[string]json.RawMessage
		if json.Unmarshal(raw, &config) != nil {
			return nil, errors.New("DigitalOcean returned an invalid model router config")
		}
		for _, key := range []string{"fallback_models", "policies"} {
			if value, ok := config[key]; ok {
				envelope.Router[key] = value
			}
		}
		data, err = json.Marshal(envelope)
		if err != nil {
			return nil, err
		}
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	resp.ContentLength = int64(len(data))
	resp.Header.Del("Content-Length")
	return resp, nil
}
