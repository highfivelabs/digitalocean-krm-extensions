// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"testing"
)

func TestAddonMetadataPreservesBooleanAndStringValues(t *testing.T) {
	const input = `[{"name":"flag","value":false},{"name":"setting","value":"rehearsal-value"}]`
	body := map[string]any{"metadata": input}
	if err := prepareAddonMetadata(t.Context(), nil, nil, nil, body); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(body["metadata"])
	if err != nil || string(raw) != input {
		t.Fatal("the add-on metadata values changed on the wire")
	}
	body["metadata"] = `[{"name":"unsupported","value":42}]`
	if err := prepareAddonMetadata(t.Context(), nil, nil, nil, body); err == nil {
		t.Fatal("accepted a numeric add-on metadata value")
	}
}
