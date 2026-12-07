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

By the numbers: `digitalocean/digitalocean` 2.109.0 (19,057,130 downloads)
has 87 resources. This repository adds **49 kinds** standing in for **56 of
87 (64%)** of them. The other 31 are in "Not covered" below.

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

**DigitalOcean specifics.** Many resources have no update call: Droplets,
volumes and volume snapshots, domains, certificates, tags, reserved and
floating IPs, container registries, database clusters, databases and
replicas. Their fields are set at create only, and a changed spec shows as
drift to fix by re-creating the object; resizing, renaming or attaching
goes through DigitalOcean's action calls, which have no kind yet. A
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
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseCluster` | `digitalocean_database_cluster` | crud | `GET /v2/databases/{database_cluster_uuid}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseConfig` | `digitalocean_database_kafka_config`, `digitalocean_database_mongodb_config`, `digitalocean_database_mysql_config`, `digitalocean_database_opensearch_config`, `digitalocean_database_postgresql_config`, `digitalocean_database_redis_config`, `digitalocean_database_valkey_config` | settings | `GET /v2/databases/{database_cluster_uuid}/config` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseConnectionPool` | `digitalocean_database_connection_pool` | crud | `GET /v2/databases/{database_cluster_uuid}/pools/{pool_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseDb` | `digitalocean_database_db` | crud | `GET /v2/databases/{database_cluster_uuid}/dbs/{database_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseFirewall` | `digitalocean_database_firewall` | settings | `GET /v2/databases/{database_cluster_uuid}/firewall` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseKafkaSchemaRegistry` | `digitalocean_database_kafka_schema_registry` | crud | `GET /v2/databases/{database_cluster_uuid}/schema-registry/{subject_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseKafkaTopic` | `digitalocean_database_kafka_topic` | crud | `GET /v2/databases/{database_cluster_uuid}/topics/{topic_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseOnlineMigration` | `digitalocean_database_online_migration` | settings | `GET /v2/databases/{database_cluster_uuid}/online-migration` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseReplica` | `digitalocean_database_replica` | crud | `GET /v2/databases/{database_cluster_uuid}/replicas/{replica_name}` |
| `database.digitalocean.hfl.dev/v1alpha1` `DatabaseUser` | `digitalocean_database_user` | crud | `GET /v2/databases/{database_cluster_uuid}/users/{username}` |
| `dedicated.digitalocean.hfl.dev/v1alpha1` `DedicatedInference` | `digitalocean_dedicated_inference` | crud | `GET /v2/dedicated-inferences/{dedicated_inference_id}` |
| `domain.digitalocean.hfl.dev/v1alpha1` `Domain` | `digitalocean_domain` | crud | `GET /v2/domains/{domain_name}` |
| `droplet.digitalocean.hfl.dev/v1alpha1` `Droplet` | `digitalocean_droplet` | crud | `GET /v2/droplets/{droplet_id}` |
| `droplet.digitalocean.hfl.dev/v1alpha1` `DropletAutoscale` | `digitalocean_droplet_autoscale` | crud | `GET /v2/droplets/autoscale/{autoscale_pool_id}` |
| `firewall.digitalocean.hfl.dev/v1alpha1` `Firewall` | `digitalocean_firewall` | crud | `GET /v2/firewalls/{firewall_id}` |
| `floating.digitalocean.hfl.dev/v1alpha1` `FloatingIp` | `digitalocean_floating_ip` | crud | `GET /v2/floating_ips/{floating_ip}` |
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

## Not covered

<!-- BEGIN generated: not covered (krmgen.py, from vendor.yaml hardBlocks and draftNotes) -->
31 of the 87 Terraform gap types have no kind: 26 are drafts (generated, never reconciled; each open item in `zz_generated.report.md`), and 5 are not built (`hardBlocks` in `hack/gen/vendor.yaml`).

| Terraform | Status | Why |
| --- | --- | --- |
| `digitalocean_agent_platform_agent` | draft `AgentPlatformAgent` | path: the best match /v2/gen-ai/agents lacks the words platform; confirm it is this resource; fields from Terraform schema; confirm against API: agentGuardrail, anthropicApiKey, apiKeyInfos, apiKeys, chatbot, chatbotIdentifiers, childAgents, createdAt, deployment, functions, ifCase, k and 15 more |
| `digitalocean_agent_platform_agent_knowledge_base_attachment` | draft `AgentPlatformAgentKnowledgeBaseAttachment` | path: the best match /v2/gen-ai/agents/{agent_uuid}/knowledge_bases lacks the words attachment, platform; confirm it is this resource; read: no GET on /v2/gen-ai/agents/{agent_uuid}/knowledge_bases/{knowledge_base_uuid} or /v2/gen-ai/agents/{agent_uuid}/knowledge_bases |
| `digitalocean_agent_platform_agent_route` | draft `AgentPlatformAgentRoute` | path: the best match /v2/vpcs/{vpc_uuid}/routes lacks the words agent, platform; confirm it is this resource; create: no POST on a collection of /v2/vpcs/{vpc_uuid}/routes and no PUT on the item path |
| `digitalocean_agent_platform_custom_model` | draft `AgentPlatformCustomModel` | path: the best match /v2/gen-ai/custom_models lacks the words agent, platform; confirm it is this resource; create: no POST on /v2/gen-ai/custom_models and no PUT on the item path |
| `digitalocean_agent_platform_function` | draft `AgentPlatformFunction` | path: the best match /v2/gen-ai/agents/{agent_uuid}/functions lacks the words platform; confirm it is this resource; read: no GET on /v2/gen-ai/agents/{agent_uuid}/functions/{function_uuid} or /v2/gen-ai/agents/{agent_uuid}/functions |
| `digitalocean_agent_platform_indexing_job_cancel` | draft `AgentPlatformIndexingJobCancel` | path: the best match /v2/gen-ai/indexing_jobs/{uuid}/cancel lacks the words agent, platform; confirm it is this resource; read: no GET on /v2/gen-ai/indexing_jobs/{uuid}/cancel |
| `digitalocean_agent_platform_knowledge_base` | draft `AgentPlatformKnowledgeBase` | path: the best match /v2/gen-ai/agents/{agent_uuid}/knowledge_bases lacks the words platform; confirm it is this resource; read: no GET on /v2/gen-ai/agents/{agent_uuid}/knowledge_bases/{knowledge_base_uuid} or /v2/gen-ai/agents/{agent_uuid}/knowledge_bases |
| `digitalocean_agent_platform_knowledge_base_data_source` | draft `AgentPlatformKnowledgeBaseDataSource` | path: the best match /v2/gen-ai/knowledge_bases/{knowledge_base_uuid}/data_sources lacks the words agent, platform; confirm it is this resource; read: no GET on the item path /v2/gen-ai/knowledge_bases/{knowledge_base_uuid}/data_sources/{data_source_uuid}; found only in a list (GET /v2/gen-ai/knowledge_bases/{knowledge_base_uuid}/data_sources): overrides.readFrom or listReads |
| `digitalocean_agent_platform_openai_api_key` | draft `AgentPlatformOpenaiApiKey` | path: the best match /v2/gen-ai/openai/keys/{uuid}/agents lacks the words platform; confirm it is this resource; create: no POST on a collection of /v2/gen-ai/openai/keys/{uuid}/agents and no PUT on the item path |
| `digitalocean_container_registry_docker_credentials` | draft `ContainerRegistryDockerCredentials` | path: the best match /v2/registry/docker-credentials lacks the words container; confirm it is this resource; create: no POST on a collection of /v2/registry/docker-credentials and no PUT on the item path |
| `digitalocean_database_advanced_mysql_config` | draft `DatabaseAdvancedMysqlConfig` | path: the best match /v2/databases lacks the words advanced, mysql; confirm it is this resource; update: no PUT or PATCH on /v2/databases/{database_cluster_uuid}: every field would be create-only (confirm, or overrides.updates) |
| `digitalocean_database_advanced_postgresql_config` | draft `DatabaseAdvancedPostgresqlConfig` | path: the best match /v2/databases lacks the words advanced, postgresql; confirm it is this resource; update: no PUT or PATCH on /v2/databases/{database_cluster_uuid}: every field would be create-only (confirm, or overrides.updates) |
| `digitalocean_database_logsink_opensearch` | draft `DatabaseLogsinkOpensearch` | A log sink's create answers it inside {"sink": ...} and its read answers it bare; the generator has no option for a create's own envelope. |
| `digitalocean_database_logsink_rsyslog` | draft `DatabaseLogsinkRsyslog` | As digitalocean_database_logsink_opensearch. |
| `digitalocean_dedicated_inference_token` | draft `DedicatedInferenceToken` | read: no GET on the item path /v2/dedicated-inferences/{dedicated_inference_id}/tokens/{token_id}; found only in a list (GET /v2/dedicated-inferences/{dedicated_inference_id}/tokens): overrides.readFrom or listReads; update: no PUT or PATCH on /v2/dedicated-inferences/{dedicated_inference_id}/tokens/{token_id}: every field would be create-only (confirm, or overrides.updates) |
| `digitalocean_droplet_snapshot` | draft `DropletSnapshot` | Made by a Droplet action (POST /v2/droplets/{droplet_id}/actions, type snapshot), read and deleted as a snapshot (/v2/snapshots/{snapshot_id}); no kind shape for a create by action yet. |
| `digitalocean_floating_ip_assignment` | draft `FloatingIpAssignment` | Assigned and unassigned by a floating IP action (POST /v2/floating_ips/{floating_ip}/actions); no kind shape for it yet. |
| `digitalocean_microvm_checkpoint` | draft `MicrovmCheckpoint` | create: no POST on /v2/microvms/checkpoints and no PUT on the item path; update: no PUT or PATCH on /v2/microvms/checkpoints/{checkpoint_id}: every field would be create-only (confirm, or overrides.updates) |
| `digitalocean_microvm_ingress` | draft `MicrovmIngress` | path: the best match /v2/microvms lacks the words ingress; confirm it is this resource; path: /v2/microvms/{microvm_id} is Microvm's already; a second kind there needs overrides.map or creates |
| `digitalocean_nfs_attachment` | draft `NfsAttachment` | Attached and detached by an NFS action (POST /v2/nfs/{nfs_id}/actions); no kind shape for it yet. |
| `digitalocean_nfs_snapshot` | draft `NfsSnapshot` | Made by an NFS action (POST /v2/nfs/{nfs_id}/actions, type snapshot), read and deleted at /v2/nfs/snapshots/{nfs_snapshot_id}; no kind shape for a create by action yet. |
| `digitalocean_project_resources` | draft `ProjectResources` | Resources are assigned to a project by POST /v2/projects/{project_id}/resources and listed by its GET; there is no call that removes one (it moves to another project); no kind shape for it yet. |
| `digitalocean_reserved_ip_assignment` | draft `ReservedIpAssignment` | Assigned and unassigned by a reserved IP action (POST /v2/reserved_ips/{reserved_ip}/actions); no kind shape for it yet. |
| `digitalocean_reserved_ipv6_assignment` | draft `ReservedIpv6Assignment` | Assigned and unassigned by a reserved IPv6 action (POST /v2/reserved_ipv6/{reserved_ipv6}/actions); no kind shape for it yet. |
| `digitalocean_spaces_bucket` | not built | Spaces buckets are managed through Spaces' S3-compatible API (per-region hosts, AWS SigV4 signing with a Spaces access key), which DigitalOcean's OpenAPI spec does not describe. |
| `digitalocean_spaces_bucket_cors_configuration` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_bucket_logging` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_bucket_object` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_bucket_policy` | not built | Spaces' S3-compatible API, as digitalocean_spaces_bucket. |
| `digitalocean_spaces_key` | draft `SpacesKey` | A Spaces key's create answers {"key": ...} and its read a list, {"keys": [...]}; the secret key is answered only by the create. |
| `digitalocean_volume_attachment` | draft `VolumeAttachment` | Attached and detached by a volume action (POST /v2/volumes/{volume_id}/actions, type attach or detach), not a resource of its own; no kind shape for it yet. |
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
