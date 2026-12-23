// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// databaseChanges are a database cluster's long-running changes, in the
// order they are made. Each takes the cluster away from online.
var databaseChanges = [][]string{{"size", "num_nodes", "storage_size_mib"}, {"version"}, {"region"}}

// The API makes one long-running change to a cluster at a time, and a sync
// decides on all of them from one read. Where a spec changes several, leave
// the first and hold the later ones at their running values: the cluster is
// not online until the first is done, and the sync after that makes the
// next.
func oneDatabaseChangeAtATime(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
	if params[kind.ID.Param] == "" {
		return nil // Not created yet: the create takes them all.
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
		return fmt.Errorf("read the running database cluster: %w", err)
	}
	running, _ := descriptor.Dig(response, kind.Envelope).(map[string]any)
	maps.Copy(body, laterDatabaseChanges(body, running))
	return nil
}

// laterDatabaseChanges is the running value of each field whose change has
// to wait for another.
func laterDatabaseChanges(body, running map[string]any) map[string]any {
	held := map[string]any{}
	changing := false
	for _, fields := range databaseChanges {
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
