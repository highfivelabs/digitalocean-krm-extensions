// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"testing"
)

func TestLogExportDestinationUsesCompleteHeaderList(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input any
		want  string
	}{
		{"no headers", []any{}, `[]`},
		{"replace credential", `[{"name":"Authorization","value":"rehearsal-value","secret":true}]`, `[{"name":"Authorization","value":"rehearsal-value","secret":true}]`},
		{"keep credential", `[{"name":"Authorization","secret":true}]`, `[{"name":"Authorization","secret":true}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"headers": tc.input}
			if err := prepareLogExportDestination(t.Context(), nil, nil, nil, body); err != nil {
				t.Fatal(err)
			}
			actual, err := json.Marshal(body["headers"])
			if err != nil || string(actual) != tc.want {
				t.Fatal("the header list did not encode as requested")
			}
		})
	}
}
