// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"testing"
)

func TestHarnessTemplateUsesRequestedImageForm(t *testing.T) {
	raw := json.RawMessage(`{"spec":{"base_template":"sandbox","image":{
		"registry":"registry.example.com","repository":"team/runtime",
		"tag":"latest","digest":"sha256:deadbeef"}}}`)
	for _, desired := range []string{
		"registry.example.com/team/runtime",
		"registry.example.com/team/runtime:latest",
		"registry.example.com/team/runtime@sha256:deadbeef",
		"registry.example.com/team/runtime:latest@sha256:deadbeef",
	} {
		fields := map[string]json.RawMessage{"template": raw}
		if err := templateBuildSource(fields, desired); err != nil {
			t.Fatal(err)
		}
		var actual map[string]any
		if err := json.Unmarshal(fields["template"], &actual); err != nil {
			t.Fatal(err)
		}
		if actual["base_template"] != "sandbox" || actual["source_oci_ref"] != desired {
			t.Fatalf("projected source: %v, want %s", actual["source_oci_ref"], desired)
		}
	}
}

func TestImageRefShowsChanges(t *testing.T) {
	const name, digest = "registry.example.com/team/runtime", "sha256:deadbeef"
	for _, tt := range []struct{ tag, desired, want string }{
		{"1.0", name + ":1.0@" + digest, name + ":1.0@" + digest},
		{"", name + ":1.0@" + digest, name + ":1.0@" + digest},
		{"1.0", name + ":2.0", name + ":1.0"},
		{"1.0", name + "@sha256:other", name + "@" + digest},
		{"1.0", name + ":2.0@" + digest, name + "@" + digest},
	} {
		if got := imageRef(name, tt.tag, digest, tt.desired); got != tt.want {
			t.Errorf("tag %q, desired %q: got %q, want %q", tt.tag, tt.desired, got, tt.want)
		}
	}
}
