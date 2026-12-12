#!/usr/bin/env bash
# Generate one OpenAPI spec snapshot per supported Redmine version into
# testdata/openapi/. Commit the results so drift is visible in diffs and
# enforced by the snapshot tests and CI.
#
# Usage:
#   ./scripts/gen-spec-snapshots.sh
#   VERSIONS="7.0.4" ./scripts/gen-spec-snapshots.sh   # subset
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SNAP_DIR="${SCRIPT_DIR}/../testdata/openapi"
# 5.1.13 exists as a release but has no published Docker image, so the 5.1
# line stays on 5.1.12 (the last tag with an image).
VERSIONS="${VERSIONS:-5.1.12 6.0.13 6.1.7 7.0.4}"

mkdir -p "${SNAP_DIR}"

for ver in ${VERSIONS}; do
  echo ">> Generating snapshot for Redmine ${ver}"
  "${SCRIPT_DIR}/gen-openapi-spec.sh" "${ver}" "${SNAP_DIR}/redmine-${ver}.yaml"
done

echo ">> Snapshots written to ${SNAP_DIR}"
