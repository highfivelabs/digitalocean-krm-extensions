// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Allow observation with an empty body. An update needs the complete pair
// because the credentials are shared by every database in the account.
func protectDatabaseMetricsCredentials(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	if len(body) > 0 {
		credentials, _ := body["credentials"].(map[string]any)
		user, _ := credentials["basic_auth_username"].(string)
		password, _ := credentials["basic_auth_password"].(string)
		if len(body) != 1 || len(credentials) != 2 || user == "" || password == "" {
			return errors.New("set both database metrics credential fields through secretRefs or omit both")
		}
	}
	// Preserve redirects, timeouts, and the guarded transport on the
	// per-reconcile client. Only the error response body is discarded.
	client := *api.HTTP
	transport := redactedErrorTransport{next: client.Transport}
	if len(body) == 0 {
		transport.refuseWrite = "set database metrics credentials through secretRefs to initialize them"
	}
	client.Transport = transport
	api.HTTP = &client
	return nil
}

// redactManagedAPIErrors keeps a provider validation error from reflecting
// credentials into the resource's conditions.
func redactManagedAPIErrors(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	client := *api.HTTP
	client.Transport = redactedErrorTransport{next: client.Transport}
	api.HTTP = &client
	return nil
}

type redactedErrorTransport struct {
	next http.RoundTripper
	// refuseWrite, when set, is the error a PUT fails with instead of being sent.
	refuseWrite string
}

func (t redactedErrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPut && t.refuseWrite != "" {
		return nil, errors.New(t.refuseWrite)
	}
	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	resp, err := next.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		_ = resp.Body.Close()
		resp.Body = http.NoBody
		resp.ContentLength = 0
		resp.Header.Del("Content-Length")
	}
	return resp, nil
}
