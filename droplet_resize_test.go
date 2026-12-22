// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
)

func TestDropletResizeDiskPreference(t *testing.T) {
	file, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(file.Kinds, func(kind descriptor.Kind) bool { return kind.Kind == "Droplet" })
	if index < 0 {
		t.Fatal("missing Droplet descriptor")
	}
	kind := &file.Kinds[index]
	var resize *descriptor.Op
	for _, action := range kind.Actions {
		for _, call := range action.Calls {
			if call.Request["type"] == "resize" {
				resize = &call
			}
		}
	}
	if resize == nil {
		t.Fatal("missing Droplet resize call")
	}
	body := map[string]any{"size": "s-2vcpu-2gb", "resize_disk": true}
	if got := reconciler.OpBody(kind.Create, body, nil, nil); got["size"] != body["size"] || got["resize_disk"] != nil {
		t.Fatalf("unexpected create body %v", got)
	}
	if got := reconciler.RequestBody(resize, body, nil, nil); got["disk"] != true {
		t.Fatalf("resize did not send disk opt-in, got %v", got)
	}
	body["resize_disk"] = false
	if got := reconciler.RequestBody(resize, body, nil, nil); got["disk"] != false {
		t.Fatalf("resize did not send explicit disk opt-out, got %v", got)
	}
	delete(body, "resize_disk")
	if got := reconciler.RequestBody(resize, body, nil, nil); got["disk"] != nil {
		t.Fatalf("resize sent unspecified disk preference, got %v", got)
	}
	r := &reconciler.Reconciler{Kind: kind}
	acted, err := r.Act(t.Context(), nil, nil, map[string]any{"resize_disk": true}, nil)
	if acted || err != nil {
		t.Fatalf("preference alone must not start a resize, acted=%t err=%v", acted, err)
	}
}
