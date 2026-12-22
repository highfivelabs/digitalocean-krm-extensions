// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

var kubernetesMinorVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// Hooks change request bodies before they are sent, by kind.
var Hooks = map[string][]reconciler.Hook{
	"DatabaseAdvancedMysqlConfig":      {advancedDatabaseChanges("mysql_parameters")},
	"DatabaseAdvancedPostgresqlConfig": {advancedDatabaseChanges("pg_parameters")},
	"KubernetesCluster":                {resolveKubernetesVersionAlias},
}

// DigitalOcean resolves version aliases when it creates a cluster. A GET
// reports the concrete version slug, and the upgrade endpoint needs a
// concrete target slug as well.
func resolveKubernetesVersionAlias(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
	version, _ := body["version"].(string)
	if params[kind.ID.Param] == "" || (version != "latest" && !kubernetesMinorVersion.MatchString(version)) {
		return nil
	}
	path, err := rest.Expand(kind.Read.Path, params)
	if err != nil {
		return err
	}
	response, err := api.DoWith(ctx, http.MethodGet, path, nil, nil)
	if errors.Is(err, rest.ErrNotFound) {
		return nil // A replacement cluster still needs its version selector.
	}
	if err != nil {
		return fmt.Errorf("read Kubernetes version: %w", err)
	}
	current, _ := descriptor.Dig(response, kind.Envelope+"/version").(string)
	if current == "" {
		return errors.New("read returned no Kubernetes version")
	}
	body["version"] = current
	return nil
}
