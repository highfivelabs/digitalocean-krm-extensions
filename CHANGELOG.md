# Changelog

What changes for someone who installs digitalocean-krm-extensions. Each
release moves its entries out of "Unreleased".

## Unreleased

- Moves to krm-rest-runtime 0.34.0, which no longer takes over a resource
  that only matches the spec and no longer sends a create again when its
  outcome is unknown. Read its upgrade steps before replacing the manager.
- `DropletSnapshot` and `NfsSnapshot`: DigitalOcean's create answers no
  snapshot ID and its API reference does not say snapshot names are unique,
  so a new object says `CreateOutcomeUnknown` and names the snapshot it
  found. Set `krm.hfl.dev/adopt-id` to that ID once you have checked it.
