# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""Bundle DigitalOcean's split OpenAPI spec into one JSON file.

digitalocean/openapi's specification/DigitalOcean-public.v2.yaml names each
operation, schema, parameter and response by a $ref to another YAML file. Here
every operation is inlined into its path, and every other object a $ref names
(a file, or a fragment of one) is put once under components/<section>/<name>,
the $ref rewritten to point there; a string a $ref names (a tag's description)
is inlined. Usage: bundle_digitalocean.py <specification dir> <out.json>
"""
import json
import os
import re
import sys

import yaml


class Loader(getattr(yaml, "CSafeLoader", yaml.SafeLoader)):
    """YAML 1.2 scalars, as the spec's own tooling reads them: only true and
    false are booleans (a property named on, yes or no stays a string), and
    dates stay strings."""


Loader.yaml_implicit_resolvers = {
    k: [(t, r) for t, r in v if t not in ("tag:yaml.org,2002:bool", "tag:yaml.org,2002:timestamp")]
    for k, v in Loader.yaml_implicit_resolvers.items()}
for ch in "tTfF":
    Loader.yaml_implicit_resolvers.setdefault(ch, []).insert(0, (
        "tag:yaml.org,2002:bool", re.compile(r"^(?:true|True|TRUE|false|False|FALSE)$")))

METHODS = ("get", "put", "post", "patch", "delete", "head", "options", "trace")
# A $ref's parent key, and the components section its target goes in.
SECTIONS = {"parameters": "parameters", "responses": "responses", "requestBody": "requestBodies",
            "examples": "examples", "headers": "headers", "links": "links"}

src, out = sys.argv[1], sys.argv[2]
root_file = os.path.join(src, "DigitalOcean-public.v2.yaml")
files = {}
hoisted = {}  # (file, fragment) -> (section, name)
components = {}


def load(path):
    if path not in files:
        with open(path) as f:
            files[path] = yaml.load(f, Loader=Loader)
    return files[path]


def target(ref, here):
    f, _, frag = ref.partition("#")
    path = os.path.normpath(os.path.join(os.path.dirname(here), f)) if f else here
    node = load(path)
    for part in [p for p in frag.split("/") if p]:
        part = part.replace("~1", "/").replace("~0", "~")
        node = node[int(part)] if isinstance(node, list) else node[part]
    return path, frag, node


def name_of(path, frag):
    rel = os.path.splitext(os.path.relpath(path, src))[0]
    rel = re.sub(r"^resources/", "", rel)
    name = rel.replace("/", ".") + (("." + frag.strip("/").replace("/", ".")) if frag.strip("/") else "")
    return re.sub(r"[^A-Za-z0-9._-]", "_", name)


def walk(node, here, parent=None, inline=False):
    if isinstance(node, list):
        return [walk(v, here, parent) for v in node]
    if not isinstance(node, dict):
        return node
    ref = node.get("$ref")
    if isinstance(ref, str):
        f, _, frag = ref.partition("#")
        if not f and here == root_file and frag.startswith("/components/"):
            return dict(node)  # already a component of the root file
        path, frag, tgt = target(ref, here)
        if inline or not isinstance(tgt, dict):
            return walk(tgt, path, parent)
        key = (path, frag)
        if key not in hoisted:
            section = SECTIONS.get(parent, "schemas")
            name = name_of(path, frag)
            hoisted[key] = (section, name)
            components.setdefault(section, {})[name] = None  # placeholder: a cycle finds it
            components[section][name] = walk(tgt, path, parent)
        section, name = hoisted[key]
        return {"$ref": f"#/components/{section}/{name}"}
    if parent == "discriminator" and isinstance(node.get("mapping"), dict):
        # A mapping's values are $refs written as strings.
        node = dict(node, mapping={k: walk({"$ref": v}, here, "schema")["$ref"] for k, v in node["mapping"].items()})
    return {k: walk(v, here, k) for k, v in node.items()}


root = load(root_file)
paths = {}
for p, item in (root.get("paths") or {}).items():
    item = walk(item, root_file, inline=True) if "$ref" in item else item
    paths[p] = {m: (walk(op, root_file, inline=True) if m in METHODS else walk(op, root_file, m))
                for m, op in item.items()}
bundle = {k: walk(v, root_file, k) for k, v in root.items() if k not in ("paths", "components")}
bundle["paths"] = paths
for section, items in (root.get("components") or {}).items():
    for name, v in (items or {}).items():
        components.setdefault(section, {})[name] = walk(v, root_file, section)
bundle["components"] = components
with open(out, "w") as f:
    json.dump(bundle, f, default=str)
ops = sum(1 for item in paths.values() for m in item if m in METHODS)
print(len(paths), "paths,", ops, "operations")
