#!/usr/bin/env bash
set -euo pipefail

# Publishes versioned linux/amd64 OCI image and Helm chart to GHCR.
# Usage: ./publish.sh 0.1.0
VERSION="${1:?Usage: $0 <semver-without-v, e.g. 0.1.0>}"
IMAGE_TAG="v${VERSION#v}"
CHART_VERSION="${VERSION#v}"
CHART_REGISTRY="oci://ghcr.io/llarco/charts"

echo "=== 1. Running Bazel tests (Go + TypeScript) ==="
bazel test --test_output=errors //pkg/... //web:typecheck_test

echo "=== 2. Pushing OCI image to GHCR (tag: $IMAGE_TAG + latest) ==="
bazel run //:push -- --tag "$IMAGE_TAG" --tag latest

echo "=== 3. Packaging and pushing OCI Helm chart ($CHART_REGISTRY/water-sources:$CHART_VERSION) ==="
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
helm lint charts/water-sources
helm package charts/water-sources \
  --version "$CHART_VERSION" \
  --app-version "$CHART_VERSION" \
  --destination "$TMP_DIR"
helm push "$TMP_DIR/water-sources-${CHART_VERSION}.tgz" "$CHART_REGISTRY"

echo "=== Published cleanly! ==="
echo "  Image: ghcr.io/llarco/water-sources/server:${IMAGE_TAG}"
echo "  Chart: ${CHART_REGISTRY}/water-sources:${CHART_VERSION}"
