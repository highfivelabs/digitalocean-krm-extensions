// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func projectAPIReads(api *rest.Client, project func(map[string]json.RawMessage) error) {
	projectAPIAnswers(api, false, project)
}

// projectAPICreates does the same for the answer to a create.
func projectAPICreates(api *rest.Client, project func(map[string]json.RawMessage) error) {
	projectAPIAnswers(api, true, project)
}

func projectAPIAnswers(api *rest.Client, creates bool, project func(map[string]json.RawMessage) error) {
	client := *api.HTTP
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	client.Transport = jsonProjectionTransport{next: next, max: api.Policy.MaxResponse(), creates: creates, project: project}
	api.HTTP = &client
}

type jsonProjectionTransport struct {
	next    http.RoundTripper
	max     int64
	creates bool // Project a create's answer instead of a read's.
	project func(map[string]json.RawMessage) error
}

func (t jsonProjectionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	method := http.MethodGet
	if t.creates {
		method = http.MethodPost
	}
	projected := err == nil && req.Method == method &&
		(resp.StatusCode == http.StatusOK || t.creates && resp.StatusCode == http.StatusCreated)
	if !projected {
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
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return nil, errors.New("DigitalOcean returned an invalid object")
	}
	if err := t.project(fields); err != nil {
		return nil, err
	}
	data, err = json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	resp.ContentLength = int64(len(data))
	resp.Header.Del("Content-Length")
	return resp, nil
}
