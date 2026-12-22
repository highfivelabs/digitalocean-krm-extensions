// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"fmt"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Hooks change request bodies before they are sent, by kind.
var Hooks = map[string][]reconciler.Hook{
	"AgentAnthropicApiKey":             {redactManagedAPIErrors},
	"AddonSaasResource":                {prepareAddonMetadata, redactManagedAPIErrors},
	"HarnessTemplate":                  {projectHarnessTemplateBuild},
	"ActionGatewayMcpServerToolPolicy": {projectEnabledServerTools},
	"AgentModelRouter":                 {normalizeGenAIModelRouterRead},
	"InsightsNotificationChannel":      {prepareInsightsNotificationChannel, redactManagedAPIErrors},
	"InsightsLogExportDestination":     {prepareLogExportDestination, redactManagedAPIErrors},
	"MonitoringSinkDestination":        {redactManagedAPIErrors},
	"SecuritySecret":                   {prepareSecuritySecret},
	"DatabaseHostnameConfig":           {normalizeDatabaseServiceNames},
	"InsightsDashboard":                {normalizeInsightsDashboard},
	"DatabaseMetricsCredentials":       {protectDatabaseMetricsCredentials},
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
