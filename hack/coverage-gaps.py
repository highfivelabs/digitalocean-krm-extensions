#!/usr/bin/env python3
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0

"""Print the uncovered OpenAPI resources in repository priority order."""

import csv
from pathlib import Path
import sys


def main():
    coverage_dir = Path(__file__).resolve().parents[1] / "docs" / "coverage"
    with (coverage_dir / "resources.csv").open(newline="", encoding="utf-8") as source:
        coverage = csv.DictReader(source)
        fields = coverage.fieldnames
        rows = list(coverage)
    services = {row["service"] for row in rows}
    priorities = {}
    with (coverage_dir / "priority.csv").open(newline="", encoding="utf-8") as source:
        for index, entry in enumerate(csv.DictReader(source)):
            service = entry["service"]
            if service not in services or service in priorities or entry["tier"] not in {"1", "2", "3"}:
                raise SystemExit(f"priority.csv: invalid or duplicate entry for {service!r}")
            priorities[service] = (int(entry["tier"]), index)

    def rank(row):
        tier, order = priorities.get(row["service"], (3, len(priorities)))
        return tier, order, row["service"], row["resource"]

    uncovered = [row for row in rows if not row["ours_kinds"] and not row["official_terraform"]]
    writer = csv.DictWriter(sys.stdout, fieldnames=["tier", *fields], lineterminator="\n")
    writer.writeheader()
    for row in sorted(uncovered, key=rank):
        writer.writerow(dict(row, tier=rank(row)[0]))


if __name__ == "__main__":
    main()
