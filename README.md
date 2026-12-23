# digitalocean-krm-extensions

Kubernetes kinds for the DigitalOcean resources that Terraform's
`digitalocean/digitalocean` provider manages: Droplets, volumes and their
snapshots, VPCs, VPC peerings and NAT gateways, firewalls, load balancers,
reserved IPs, domains and their records, Kubernetes clusters and node
pools, managed databases (clusters, databases, users, connection pools,
replicas, firewalls, configuration, Kafka topics), App Platform apps, CDN
endpoints, container registries, certificates, SSH keys, tags, projects,
uptime checks and alerts, and monitoring alerts. DigitalOcean publishes no
Kubernetes operator for these.

See the [generated kind report](zz_generated.report.md) for the current
Terraform coverage and blocked types, and the [API coverage report](docs/coverage/README.md)
for inventory and prioritization.

**Readiness:** every kind is `fake`: proven against the fake API built from
`types.yaml` (`TestEveryKindOnFake`, and the rehearsal cassettes in
`hack/fake/cassettes`), not yet against the real API. There is no live test
account yet, so `hack/live/live.yaml` lists no kinds.

## How it works

DigitalOcean publishes its API's OpenAPI spec
([digitalocean/openapi](https://github.com/digitalocean/openapi),
Apache-2.0), split into one file per operation and model.
`hack/gen/fetch-specs.sh` fetches it at the commit `hack/gen/vendor.yaml`
pins and bundles it into one file (`hack/gen/bundle_digitalocean.py`).
[krm-rest-runtime](https://github.com/highfivelabs/krm-rest-runtime)'s
generator reads it with `hack/gen/vendor.yaml`, which keeps the `/v2` API
(the spec also describes agent and inference APIs on other hosts) and
corrects the matching of Terraform types to API paths, and writes:

- `types.yaml`: per kind, its API calls, path parameters and Terraform equivalents
- `config/crds/`: one CRD per kind, its spec the API's request body
- `zz_generated.report.md`: the full list, with the draft kinds' open items

One generic manager (`cmd/manager`) runs every kind on krm-rest-runtime's
reconciler: it creates the resource, reads it back every 10 minutes and puts
back anything changed outside Kubernetes, and deletes it with the object.
Spec fields keep the API's own names, so DigitalOcean's API reference
applies field for field. Path parameters are spec fields too. Field
descriptions are the spec's own words; `NOTICE` gives the attribution.

The API wraps each object in a key named for it (`{"droplet": {...}}`);
the manager unwraps it. Requests keep to DigitalOcean's rate limit for a
token (5,000 an hour): 1.25 a second, unless the manager's `--api-qps`
names another.

**DigitalOcean specifics.** Many resources have no update call: volume
snapshots, domains, certificates, tags, reserved and floating IPs, container
registries, databases and replicas. Their fields are set at create only, and
a changed spec shows as drift to fix by re-creating the object. Droplets,
volumes and database clusters change some fields through DigitalOcean's
action calls (below). A
database cluster's, replica's and connection pool's connection details
(`connection`, `private_connection`, `standby_connection` and the like:
their `password` and `uri`) are never kept in the status: an object that
sets `spec.writeSecretRef.name` gets them in that Secret, as it gets a
database user's `password` and `access_key`. `ContainerRegistry` stands in
for both `digitalocean_container_registry` and
`digitalocean_container_registries`, on the `/v2/registries` API, which
replaces the deprecated single-registry `/v2/registry`. `DatabaseConfig`
is a database cluster's configuration (`/v2/databases/{id}/config`), one
kind for every engine's `digitalocean_database_*_config` type.
`DatabaseEvictionPolicy`, `DatabaseSqlMode`, and `DatabaseStorageAutoscale`
manage their settings on an existing cluster. Set `spec.databaseClusterUuid`
to its ID or supply it through `spec.fieldRefs.databaseClusterUuid`. Deleting
one of these objects leaves the setting in place. For MySQL, manage SQL mode
through a single object, either `DatabaseSqlMode` or `DatabaseConfig`.

`DatabaseMetricsCredentials` manages one username and password shared by all
managed databases in the account. Use one object per account. Set
`spec.secretRefs` for both `credentials.basic_auth_username` and
`credentials.basic_auth_password` to rotate the pair. Omit both references
to read existing credentials. Set `spec.writeSecretRef.name` to export them
using the same dotted keys in a separate Kubernetes Secret.

`SecuritySecret` manages one DigitalOcean Secrets Manager secret in a fixed
region. Set `spec.secretRefs.values` to a Kubernetes Secret key containing a
nonempty JSON object of string values. The map is authoritative. An update
removes keys omitted from the input. To export the current map, set
`spec.writeSecretRef.name` to a separate Secret. Its `values` key contains
JSON, and the controller omits values from status. Deleting the Kubernetes
object requests DigitalOcean's recoverable deletion. Use
`krm.hfl.dev/deletion-policy: abandon` to keep the DigitalOcean secret.

```mermaid
flowchart LR
    source["Input Kubernetes Secret"] --> controller["KRM controller"]
    controller -->|"Versioned update"| service["DigitalOcean Secrets Manager"]
    service -->|"Current version and values"| controller
    controller --> output["Optional output Kubernetes Secret"]
```

`InsightsLogExportDestination` takes an HTTPS OTLP/HTTP base endpoint.
Set `spec.headers: []` explicitly for a collector that needs no headers,
or set `spec.secretRefs.headers` to a Secret key containing a JSON array
of `{name, value, secret}` objects. Each update sends the complete list.
Use `secret: true` without a value to retain an existing secret header.
A log export policy can reference the destination's `status.id`.
In an `InsightsLogExportPolicy`, an empty `spec.resource_urns` exports the logs
of **every resource in the region**. To stop an export, set `spec.enabled:
false` rather than emptying the list.

`InsightsNotificationChannel` accepts exactly one of `email`, `slack`,
and `webhook`. Use dotted `spec.secretRefs` keys for `slack.webhook_url`,
`webhook.url`, `webhook.headers`, `webhook.basic_auth.password`,
`webhook.bearer_token.token`, and `webhook.signature.secret` as applicable.
The `webhook.headers` Secret key contains a JSON object of string values.

An `Agent`'s model settings (`temperature`, `top_p`, `k`, `max_tokens`,
`retrieval_method` and the like), its `allowed_domains` and its `visibility`
are not part of DigitalOcean's create call. The controller applies them in
the first sync after the agent exists, so an agent has its defaults for a
moment. Setting any of them on an object that manages an existing agent
changes that agent.

`AgentApiKey` makes an API key for one agent. DigitalOcean answers the key
once, when it is created: set `spec.writeSecretRef.name` before creating the
object, or the key is lost and the object has to be made again.

`AgentWorkspaceMembership` moves the agents in `spec.agent_uuids` into a
workspace. The API has no call that takes one out, so an agent removed from
the list stays where it is until another workspace claims it, and deleting
the object moves nothing. Agents the list does not name are left alone.

`KnowledgeBaseIndexingSchedule` is a knowledge base's one indexing schedule,
in UTC, with Monday as day 1. DigitalOcean has no call that changes a
schedule: delete the object and create it again. The same goes for an
`AgentEvaluationMetric`, because DigitalOcean gives an updated metric a new
UUID. An `AgentEvaluationTestCase` cannot be deleted through the API, so
deleting the object leaves the test case in the account.

`HarnessTrigger` starts an agent session on a webhook or a schedule. A
webhook's signing secret is answered once, at create: set
`spec.writeSecretRef.name` first. `FunctionNamespaceAccessKey` keeps its
`secret` the same way. Give a trigger's Slack URL, a `HarnessConfig`'s
manifest when it declares secret values, and a `Sandbox`'s `env_vars` through
`spec.secretRefs`. A `HarnessConfig`, `Sandbox` and `SandboxSnapshot` cannot be
changed: make a new object.

`InsightsResourceSignals` turns DigitalOcean's metrics, logs and traces on or
off for one resource, named by its URN. Deleting the object leaves them as
they are.

## Install

```sh
kubectl kustomize config/default | KO_DOCKER_REPO=<registry> ko resolve -f - | kubectl apply --server-side -f -
```

Then, in each namespace that manages DigitalOcean resources, a Secret with
`token` (a personal access token, or an OAuth token) and a Connection named
`default` (`config/samples/connection.yaml`). Secret values (a custom
certificate's `private_key`) go in a Kubernetes Secret, not the spec:
`spec.secretRefs: {<field>: {name, key}}` fills that body field.

To run only some API groups, install those groups' CRDs from `config/crds`
and pass `--groups` to the manager.

To include disk growth in a `Droplet` size change, set
`spec.resize_disk: true`. The flag applies when `spec.size` changes.
DigitalOcean cannot shrink a resized Droplet disk. A new Droplet can name its
initial volumes in `spec.volumes`. Manage later attachments with
`VolumeAttachment`.

To resize a running `DatabaseCluster` when `spec.size`, `spec.num_nodes` or
`spec.storage_size_mib` differs from it, set `spec.resize_in_place: true`.
Without it the difference is reported as an error and nothing changes. While
it is set, a size or node count changed outside Kubernetes is set back to the
manifest's. `spec.maintenance_window` moves the cluster's maintenance and
needs no opt-in.
`spec.storage_size_mib` is a minimum for an existing cluster: storage that
autoscaling or a person has grown is never resized down.

`spec.version` upgrades a cluster to another major version of its engine, and
`spec.region` migrates it to another region. They need
`spec.upgrade_in_place: true` and `spec.migrate_in_place: true`. An upgrade
cannot be undone, and DigitalOcean refuses a lower version.

These also change in place, each with its own opt-in, because most change
what DigitalOcean bills. Without the opt-in the difference is reported as an
error, and the object's other changes wait.

| Kind | Fields | Opt-in |
| --- | --- | --- |
| `Droplet` | `backups`, `ipv6` | `change_features_in_place` |
| `Nfs` | `size_gib`, `performance_tier` | `resize_in_place` |
| `VectorDatabase` | `size` | `resize_in_place` |
| `AddonSaasResource` | `plan_slug` | `change_plan_in_place` |

DigitalOcean cannot turn a Droplet's IPv6 off again, so `ipv6: false` on a
Droplet that has it is an error, with or without the opt-in.
`spec.backup_policy` is sent when backups are turned on. A later change to it
alone is reported as an error: turn backups off and on again to apply it.

`ContainerRegistrySubscription` is the account's one container registry plan.
Use one object per account. Deleting it leaves the plan as it is.

A `VectorDatabase` can declare Weaviate settings in `spec.config`. The
manager applies them once the database is active. Changes to `spec.tags`
use the separate tags endpoint.

To upgrade a `KubernetesCluster` in place, set `spec.upgrade_in_place: true`
and set `spec.version` to an exact version slug from DigitalOcean's available
upgrades for that cluster. The upgrade cannot be undone. Without the opt-in, a
version that differs is reported as an error and no upgrade starts.
Aliases such as `latest` and `1.36` select a version at creation time.
An alias for a different minor version than the running one is reported as
an error.
When DigitalOcean upgrades a cluster automatically, update any pinned
version in its manifest to match: until then the object reports the
difference, and its other changes wait.

Upgrading the manager never makes one of these opt-in changes by itself. It
does apply a changed database maintenance window, and changed
`VectorDatabase` settings, tags and project, to existing objects.

A VPC and a Droplet in it:

```yaml
apiVersion: vpc.digitalocean.hfl.dev/v1alpha1
kind: Vpc
metadata:
  name: web
spec:
  name: web
  region: nyc3
  ip_range: 10.10.10.0/24
---
apiVersion: droplet.digitalocean.hfl.dev/v1alpha1
kind: Droplet
metadata:
  name: web-1
spec:
  name: web-1
  region: nyc3
  size: s-1vcpu-1gb
  image: ubuntu-24-04-x64
  fieldRefs:
    vpc_uuid: {kind: Vpc, name: web}
```

A `Vpc` with `spec.default: true` becomes its region's default VPC, and a
`Project` with `spec.is_default: true` the account's default project. Either
is applied after the create and takes the place of the current default. Set
it on one object only: two objects that both claim it take it from each other
at every sync. DigitalOcean does not delete a default VPC, so make another
one the default first.

`ByoipPrefix` announces your address range when `spec.advertise` is true and
withdraws it when false. Withdrawing a range stops traffic to its addresses.

`VpcSubnetRoute` is one static route of a VPC subnet. A Droplet target is
named by its numeric ID (`do:droplet:123456`), not its UUID.

## Kinds

| Kind | Terraform equivalent | Shape | Read |
| --- | --- | --- | --- |
| `action.digitalocean.hfl.dev/v1alpha1` `ActionGatewayConnection` | `digitalocean_action_gateway_connection` | crud | `GET /v2/action-gateway/connections/{id}` |
| `action.digitalocean.hfl.dev/v1alpha1` `ActionGatewayEndpoint` | `digitalocean_action_gateway_endpoint` | crud | `GET /v2/action-gateway/endpoints/{endpoint_id}` |
| `action.digitalocean.hfl.dev/v1alpha1` `ActionGatewayMcpServer` | `digitalocean_action_gateway_mcp_server` | crud | `GET /v2/action-gateway/mcp-servers/{server_ref}` |
| `action.digitalocean.hfl.dev/v1alpha1` `ActionGatewayProviderCredential` | `digitalocean_action_gateway_provider_credential` | crud | `GET /v2/action-gateway/provider-credentials/{id}` |
| `action.digitalocean.hfl.dev/v1alpha1` `ActionGatewayToolbelt` | `digitalocean_action_gateway_toolbelt` | crud | `GET /v2/action-gateway/toolbelts/{name}` |
| `app.digitalocean.hfl.dev/v1alpha1` `App` | `digitalocean_app` | crud | `GET /v2/apps/{id}` |
| `byoip.digitalocean.hfl.dev/v1alpha1` `ByoipPrefix` | `digitalocean_byoip_prefix` | crud | `GET /v2/byoip_prefixes/{byoip_prefix_uuid}` |
| `cdn.digitalocean.hfl.dev/v1alpha1` `Cdn` | `digitalocean_cdn` | crud | `GET /v2/cdn/endpoints/{cdn_id}` |
| `certificate.digitalocean.hfl.dev/v1alpha1` `Certificate` | `digitalocean_certificate` | crud | `GET /v2/certificates/{certificate_id}` |
| `container.digitalocean.hfl.dev/v1alpha1` `ContainerRegistry` | `digitalocean_container_registries`, `digitalocean_container_registry` | crud | `GET /v2/registries/{registry_name}` |
| `custom.digitalocean.hfl.dev/v1alpha1` `CustomImage` | `digitalocean_custom_image` | crud | `GET /v2/images/{image_id}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseAdvancedMysqlConfig` | `digitalocean_database_advanced_mysql_config` | settings | `GET /v2/databases/{database_cluster_uuid}/config` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseAdvancedPostgresqlConfig` | `digitalocean_database_advanced_postgresql_config` | settings | `GET /v2/databases/{database_cluster_uuid}/config` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseCluster` | `digitalocean_database_cluster` | crud | `GET /v2/databases/{database_cluster_uuid}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseConfig` | `digitalocean_database_kafka_config`, `digitalocean_database_mongodb_config`, `digitalocean_database_mysql_config`, `digitalocean_database_opensearch_config`, `digitalocean_database_postgresql_config`, `digitalocean_database_redis_config`, `digitalocean_database_valkey_config` | settings | `GET /v2/databases/{database_cluster_uuid}/config` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseConnectionPool` | `digitalocean_database_connection_pool` | crud | `GET /v2/databases/{database_cluster_uuid}/pools/{pool_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseDb` | `digitalocean_database_db` | crud | `GET /v2/databases/{database_cluster_uuid}/dbs/{database_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseEvictionPolicy` | `digitalocean_database_cluster` | settings | `GET /v2/databases/{database_cluster_uuid}/eviction_policy` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseFirewall` | `digitalocean_database_firewall` | settings | `GET /v2/databases/{database_cluster_uuid}/firewall` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseKafkaSchemaRegistry` | `digitalocean_database_kafka_schema_registry` | crud | `GET /v2/databases/{database_cluster_uuid}/schema-registry/{subject_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseKafkaSchemaRegistryConfig` | | settings | `GET /v2/databases/{database_cluster_uuid}/schema-registry/config` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseKafkaSchemaRegistrySubjectConfig` | | settings | `GET /v2/databases/{database_cluster_uuid}/schema-registry/config/{subject_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseKafkaTopic` | `digitalocean_database_kafka_topic` | crud | `GET /v2/databases/{database_cluster_uuid}/topics/{topic_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseMetricsCredentials` | | settings | `GET /v2/databases/metrics/credentials` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseOnlineMigration` | `digitalocean_database_online_migration` | settings | `GET /v2/databases/{database_cluster_uuid}/online-migration` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseReplica` | `digitalocean_database_replica` | crud | `GET /v2/databases/{database_cluster_uuid}/replicas/{replica_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseHostnameConfig` | | settings | `GET /v2/databases/{database_cluster_uuid}/do_settings` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseSqlMode` | `digitalocean_database_cluster` | settings | `GET /v2/databases/{database_cluster_uuid}/sql_mode` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseStorageAutoscale` | `digitalocean_database_cluster` | settings | `GET /v2/databases/{database_cluster_uuid}/autoscale` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseUser` | `digitalocean_database_user` | crud | `GET /v2/databases/{database_cluster_uuid}/users/{username}` |
| `dedicated.digitalocean.hfl.dev/v1alpha1` `DedicatedInference` | `digitalocean_dedicated_inference` | crud | `GET /v2/dedicated-inferences/{dedicated_inference_id}` |
| `domain.digitalocean.hfl.dev/v1alpha1` `Domain` | `digitalocean_domain` | crud | `GET /v2/domains/{domain_name}` |
| `droplet.digitalocean.hfl.dev/v1alpha1` `Droplet` | `digitalocean_droplet` | crud | `GET /v2/droplets/{droplet_id}` |
| `droplet.digitalocean.hfl.dev/v1alpha1` `DropletAutoscale` | `digitalocean_droplet_autoscale` | crud | `GET /v2/droplets/autoscale/{autoscale_pool_id}` |
| `firewall.digitalocean.hfl.dev/v1alpha1` `Firewall` | `digitalocean_firewall` | crud | `GET /v2/firewalls/{firewall_id}` |
| `floating.digitalocean.hfl.dev/v1alpha1` `FloatingIp` | `digitalocean_floating_ip` | crud | `GET /v2/floating_ips/{floating_ip}` |
| `function.digitalocean.hfl.dev/v1alpha1` `FunctionNamespace` | | crud | `GET /v2/functions/namespaces/{namespace_id}` |
| `function.digitalocean.hfl.dev/v1alpha1` `FunctionTrigger` | | crud | `GET /v2/functions/namespaces/{namespace_id}/triggers/{trigger_name}` |
| `insights.digitalocean.hfl.dev/v1alpha1` `InsightsAlertRule` | | crud | `GET /v2/insights/alert-rules/{id}` |
| `insights.digitalocean.hfl.dev/v1alpha1` `InsightsDashboard` | | crud | `GET /v2/insights/dashboards/{uuid}` |
| `kubernetes.digitalocean.hfl.dev/v1alpha1` `KubernetesCluster` | `digitalocean_kubernetes_cluster` | crud | `GET /v2/kubernetes/clusters/{cluster_id}` |
| `kubernetes.digitalocean.hfl.dev/v1alpha1` `KubernetesNodePool` | `digitalocean_kubernetes_node_pool` | crud | `GET /v2/kubernetes/clusters/{cluster_id}/node_pools/{node_pool_id}` |
| `loadbalancer.digitalocean.hfl.dev/v1alpha1` `Loadbalancer` | `digitalocean_loadbalancer` | crud | `GET /v2/load_balancers/{lb_id}` |
| `microvm.digitalocean.hfl.dev/v1alpha1` `Microvm` | `digitalocean_microvm` | crud | `GET /v2/microvms/{microvm_id}` |
| `monitor.digitalocean.hfl.dev/v1alpha1` `MonitorAlert` | `digitalocean_monitor_alert` | crud | `GET /v2/monitoring/alerts/{alert_uuid}` |
| `nfs.digitalocean.hfl.dev/v1alpha1` `Nfs` | `digitalocean_nfs` | crud | `GET /v2/nfs/{nfs_id}` |
| `nfs.digitalocean.hfl.dev/v1alpha1` `NfsAccessPoint` | `digitalocean_nfs_access_point` | crud | `GET /v2/nfs/access_points/{access_point_id}` |
| `partner.digitalocean.hfl.dev/v1alpha1` `PartnerAttachment` | `digitalocean_partner_attachment` | crud | `GET /v2/partner_network_connect/attachments/{pa_id}` |
| `project.digitalocean.hfl.dev/v1alpha1` `Project` | `digitalocean_project` | crud | `GET /v2/projects/{project_id}` |
| `record.digitalocean.hfl.dev/v1alpha1` `Record` | `digitalocean_record` | crud | `GET /v2/domains/{domain_name}/records/{domain_record_id}` |
| `reserved.digitalocean.hfl.dev/v1alpha1` `ReservedIp` | `digitalocean_reserved_ip` | crud | `GET /v2/reserved_ips/{reserved_ip}` |
| `reserved.digitalocean.hfl.dev/v1alpha1` `ReservedIpv6` | `digitalocean_reserved_ipv6` | crud | `GET /v2/reserved_ipv6/{reserved_ipv6}` |
| `ssh.digitalocean.hfl.dev/v1alpha1` `SshKey` | `digitalocean_ssh_key` | crud | `GET /v2/account/keys/{ssh_key_identifier}` |
| `tag.digitalocean.hfl.dev/v1alpha1` `Tag` | `digitalocean_tag` | crud | `GET /v2/tags/{tag_id}` |
| `uptime.digitalocean.hfl.dev/v1alpha1` `UptimeAlert` | `digitalocean_uptime_alert` | crud | `GET /v2/uptime/checks/{check_id}/alerts/{alert_id}` |
| `uptime.digitalocean.hfl.dev/v1alpha1` `UptimeCheck` | `digitalocean_uptime_check` | crud | `GET /v2/uptime/checks/{check_id}` |
| `vector.digitalocean.hfl.dev/v1alpha1` `VectorDatabase` | `digitalocean_vector_database` | crud | `GET /v2/vector-databases/{id}` |
| `volume.digitalocean.hfl.dev/v1alpha1` `Volume` | `digitalocean_volume` | crud | `GET /v2/volumes/{volume_id}` |
| `volume.digitalocean.hfl.dev/v1alpha1` `VolumeSnapshot` | `digitalocean_volume_snapshot` | crud | `GET /v2/volumes/snapshots/{snapshot_id}` |
| `vpc.digitalocean.hfl.dev/v1alpha1` `Vpc` | `digitalocean_vpc` | crud | `GET /v2/vpcs/{vpc_id}` |
| `vpc.digitalocean.hfl.dev/v1alpha1` `VpcNatGateway` | `digitalocean_vpc_nat_gateway` | crud | `GET /v2/vpc_nat_gateways/{id}` |
| `vpc.digitalocean.hfl.dev/v1alpha1` `VpcPeering` | `digitalocean_vpc_peering` | crud | `GET /v2/vpc_peerings/{vpc_peering_id}` |
| `vpc.digitalocean.hfl.dev/v1alpha1` `VpcSubnet` | | crud | `GET /v2/vpcs/{vpc_uuid}/subnets/{subnet_uuid}` |

## Not covered

<!-- BEGIN generated: not covered (krmgen.py, from vendor.yaml hardBlocks and draftNotes) -->
7 of the 87 Terraform gap types have no kind: 7 are not built (`hardBlocks` in `hack/gen/vendor.yaml`).

| Terraform | Status | Why |
| --- | --- | --- |
| `digitalocean_agent_platform_indexing_job_cancel` | not built | Not a resource: PUT /v2/gen-ai/indexing_jobs/{uuid}/cancel is a one-time operation on a job. It leaves nothing to read back, repair or delete. |
| `digitalocean_container_registry_docker_credentials` | not built | Not a resource: each GET of docker-credentials answers a new credential. Nothing is created that could be read back, updated or deleted. |
| `digitalocean_spaces_bucket` | not built | Spaces buckets are managed through Spaces' S3-compatible API (per-region hosts, AWS SigV4 signing with a Spaces access key), which DigitalOcean's OpenAPI spec does not describe. |
| `digitalocean_spaces_bucket_cors_configuration` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_bucket_logging` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_bucket_object` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_bucket_policy` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
<!-- END generated: not covered -->

## For agents (MCP)

`cmd/mcp` serves this repository's kinds over the Model Context Protocol
(stdio), from `types.yaml`, `config/crds` and the live tests' records.
`.mcp.json` registers it, so an agent session opened in this repository has
it without setup. Elsewhere, run it from the repository root:

```sh
go run ./cmd/mcp
```

Its tools: `list_kinds`, `find_kinds_for_terraform`, `describe_kind` (every
field, the REST calls, the live record), `example` (the live-tested spec
where there is one), `validate_manifest` (the CRD schema, as the API server
checks it) and `plan_on_fake` (the controller run against the fake API, with
every REST call it makes). Nothing it does reaches the real API.
krm-rest-runtime's README ("For agents") has the details.

## Coverage priorities

The API coverage report is in [docs/coverage](docs/coverage/README.md).
Edit [priority.csv](docs/coverage/priority.csv) to rank services. Tier 1
covers platform foundations, tier 2 covers application and security services,
and unlisted services default to tier 3. Within each tier, the priority file's
row order breaks ties. The Registry sources record where Terraform modules
exist. They do not measure use of individual API operations.

Run `python3 hack/coverage-gaps.py` for the uncovered API resources in priority
order. The list uses the pinned OpenAPI inventory. Field parity on existing
kinds and APIs outside the spec, such as Spaces buckets, are tracked separately.

## Regenerate

```sh
hack/gen/generate.sh             # needs git, python3 + pyyaml, and krm-rest-runtime beside this repo
go test ./...
```

To move to a new spec commit, change it in `hack/gen/fetch-specs.sh` and
`hack/gen/vendor.yaml`, delete `hack/gen/specs/`, and run
`hack/gen/generate.sh`. To move to a new provider release, change
`tf_version` (and the gap list) in `hack/gen/terraform-gaps.json`, run
krm-rest-runtime's `gen/tfschema.py hack/gen/vendor.yaml` (needs
terraform), then `hack/gen/generate.sh`, and commit what changes.
