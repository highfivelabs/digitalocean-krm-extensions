// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// databaseChanges and nfsChanges are the long-running changes of a database
// cluster and of an NFS share, in the order they are made.
var (
	databaseChanges = [][]string{{"size", "num_nodes", "storage_size_mib"}, {"version"}, {"region"}}
	nfsChanges      = [][]string{{"size_gib"}, {"performance_tier"}}
)

// A sync decides on every action from one read, so a spec that changes
// several things at once would start the second while the first runs. Leave
// the first and hold the later ones at their running values: a later sync
// makes the next.
func oneChangeAtATime(changes [][]string) reconciler.Hook {
	return func(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
		if params[kind.ID.Param] == "" {
			return nil // Not created yet: the create takes them all.
		}
		set := 0
		for _, fields := range changes {
			if slices.ContainsFunc(fields, func(field string) bool { return body[field] != nil }) {
				set++
			}
		}
		if set < 2 {
			return nil // One change at most: nothing to hold back.
		}
		path, err := rest.Expand(kind.Read.Path, params)
		if err != nil {
			return err
		}
		response, err := api.DoWith(ctx, http.MethodGet, path, nil, nil)
		if errors.Is(err, rest.ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the running settings: %w", err)
		}
		running, _ := descriptor.Dig(response, kind.Envelope).(map[string]any)
		maps.Copy(body, laterChanges(changes, body, running))
		return nil
	}
}

// laterChanges is the running value of each field whose change has to wait
// for another.
func laterChanges(changes [][]string, body, running map[string]any) map[string]any {
	held := map[string]any{}
	changing := false
	for _, fields := range changes {
		differs := false
		for _, field := range fields {
			want, set := body[field]
			have, known := running[field]
			if !set || !known || descriptor.Text(want) == descriptor.Text(have) {
				continue
			}
			if changing {
				held[field] = have
			}
			differs = true
		}
		changing = changing || differs
	}
	return held
}
