// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

var kubernetesMinorVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// Hooks change request bodies before they are sent, by kind.
var Hooks = map[string][]reconciler.Hook{
	"AgentAnthropicApiKey":             {redactManagedAPIErrors},
	"AgentApiKey":                      {redactManagedAPIErrors},
	"AddonSaasResource":                {prepareAddonMetadata, redactManagedAPIErrors, changeInPlaceOnlyIf(optIns{"plan_slug": "change_plan_in_place"})},
	"VectorDatabase":                   {changeInPlaceOnlyIf(optIns{"size": "resize_in_place"})},
	"Nfs":                              {changeInPlaceOnlyIf(optIns{"size_gib": "resize_in_place", "performance_tier": "resize_in_place"}), oneChangeAtATime(nfsChanges)},
	"HarnessConfig":                    {redactManagedAPIErrors},
	"HarnessTrigger":                   {projectTriggerSecret, redactManagedAPIErrors},
	"SandboxTemplate":                  {projectHarnessTemplateBuild},
	"Sandbox":                          {redactManagedAPIErrors},
	"FunctionNamespaceAccessKey":       {redactManagedAPIErrors},
	"InsightsResourceSignals":          {projectResourceSignals},
	"HarnessTemplate":                  {projectHarnessTemplateBuild},
	"ActionGatewayMcpServerToolPolicy": {projectEnabledServerTools},
	"ByoipPrefix":                      {projectAdvertisedPrefix},
	"AgentModelRouter":                 {normalizeGenAIModelRouterRead},
	"Agent":                            {projectAgentSettings},
	"AgentWorkspaceMembership":         {projectWorkspaceAgents},
	"InsightsNotificationChannel":      {prepareInsightsNotificationChannel, redactManagedAPIErrors},
	"InsightsLogExportDestination":     {prepareLogExportDestination, redactManagedAPIErrors},
	"MonitoringSinkDestination":        {redactManagedAPIErrors},
	"SecuritySecret":                   {prepareSecuritySecret},
	"Droplet":                          {projectDropletFeatures, refuseIPv6Off, changeInPlaceOnlyIf(optIns{"backups": "change_features_in_place", "ipv6": "change_features_in_place"})},
	"ContainerRegistrySubscription":    {projectRegistryTier},
	"DatabaseHostnameConfig":           {normalizeDatabaseServiceNames},
	"InsightsDashboard":                {normalizeInsightsDashboard},
	"DatabaseMetricsCredentials":       {protectDatabaseMetricsCredentials},
	"DatabaseAdvancedMysqlConfig":      {advancedDatabaseChanges("mysql_parameters")},
	"DatabaseAdvancedPostgresqlConfig": {advancedDatabaseChanges("pg_parameters")},
	"KubernetesCluster":                {resolveKubernetesVersionAlias, changeInPlaceOnlyIf(optIns{"version": "upgrade_in_place"})},
	"DatabaseCluster": {keepGrownDatabaseStorage, changeInPlaceOnlyIf(optIns{
		"size": "resize_in_place", "num_nodes": "resize_in_place", "storage_size_mib": "resize_in_place",
		"version": "upgrade_in_place", "region": "migrate_in_place",
	}), oneChangeAtATime(databaseChanges), projectMaintenanceHour},
}

// DNS names are case-insensitive. An omitted or null service_cnames in a
// response is also an empty set. Avoid rewriting an already empty set,
// since these changes roll the managed database nodes.
func normalizeDatabaseServiceNames(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
	names, set := body["service_cnames"].([]any)
	if !set {
		return nil
	}
	for i, value := range names {
		name, ok := value.(string)
		if !ok {
			return fmt.Errorf("spec.service_cnames[%d] must be a DNS name", i)
		}
		names[i] = strings.ToLower(name)
	}
	if len(names) > 0 {
		return nil
	}
	path, err := rest.Expand(kind.Read.Path, params)
	if err != nil {
		return err
	}
	response, err := api.DoWith(ctx, kind.Read.Method, path, nil, nil)
	if err != nil {
		return fmt.Errorf("read service hostnames: %w", err)
	}
	if descriptor.Dig(response, kind.Envelope+"/service_cnames") == nil {
		delete(body, "service_cnames")
	}
	return nil
}

// Storage autoscaling raises storage_size_mib above what the spec says, and
// the resize action sends the spec's value. On an existing cluster the spec's
// value is a minimum: a larger observed size is kept, never resized down.
func keepGrownDatabaseStorage(ctx context.Context, api *rest.Client, kind *descriptor.Kind, params map[string]string, body map[string]any) error {
	desired, set := body["storage_size_mib"]
	if !set || params[kind.ID.Param] == "" {
		return nil
	}
	path, err := rest.Expand(kind.Read.Path, params)
	if err != nil {
		return err
	}
	response, err := api.DoWith(ctx, http.MethodGet, path, nil, nil)
	if errors.Is(err, rest.ErrNotFound) {
		return nil // A replacement cluster takes the spec's size.
	}
	if err != nil {
		return fmt.Errorf("read database storage size: %w", err)
	}
	current := descriptor.Dig(response, kind.Envelope+"/storage_size_mib")
	have, haveErr := strconv.ParseFloat(fmt.Sprint(current), 64)
	want, wantErr := strconv.ParseFloat(fmt.Sprint(desired), 64)
	if haveErr == nil && wantErr == nil && have > want {
		body["storage_size_mib"] = current
	}
	return nil
}

// DigitalOcean takes a maintenance hour as HH:MM and reports it with seconds.
// Reads are compared in the form the spec writes, or the window would be sent
// again at every sync.
func projectMaintenanceHour(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	window, _ := body["maintenance_window"].(map[string]any)
	desired, _ := window["hour"].(string)
	if desired == "" {
		return nil
	}
	projectAPIReads(api, func(fields map[string]json.RawMessage) error {
		return maintenanceHourAsWritten(fields, desired)
	})
	return nil
}

func maintenanceHourAsWritten(fields map[string]json.RawMessage, desired string) error {
	var database, window map[string]json.RawMessage
	var hour string
	found := json.Unmarshal(fields["database"], &database) == nil &&
		json.Unmarshal(database["maintenance_window"], &window) == nil &&
		json.Unmarshal(window["hour"], &hour) == nil
	if !found || hour != desired+":00" {
		return nil // Nothing to rewrite.
	}
	var err error
	if window["hour"], err = json.Marshal(desired); err != nil {
		return err
	}
	if database["maintenance_window"], err = json.Marshal(window); err != nil {
		return err
	}
	fields["database"], err = json.Marshal(database)
	return err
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
	// An alias for another minor version asks for an upgrade, which needs an
	// exact slug: say so instead of treating it as the running version.
	if version != "latest" && !strings.HasPrefix(current, version+".") {
		return fmt.Errorf("spec.version %q does not match the running version %s: to upgrade, set an exact version slug from the cluster's available upgrades", version, current)
	}
	body["version"] = current
	return nil
}
