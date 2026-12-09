"""Custom Bazel rule for publishing a versioned OCI image and Helm chart together."""

def _rlocation(workspace_name, file):
    if file.short_path.startswith("../"):
        return file.short_path[3:]
    return "{}/{}".format(workspace_name, file.short_path)

def _release_publish_impl(ctx):
    helm_toolchain = ctx.toolchains["@rules_helm//helm:toolchain_type"]
    helm_bin = helm_toolchain.helm
    oci_push_bin = ctx.executable.oci_push

    script = ctx.actions.declare_file(ctx.label.name + ".sh")

    ws = ctx.workspace_name
    oci_push_rloc = _rlocation(ws, oci_push_bin)
    helm_rloc = _rlocation(ws, helm_bin)
    chart_dir_rloc = "{}/{}".format(ws, ctx.attr.chart_dir)

    content = """#!/usr/bin/env bash
set -euo pipefail

# Locate Bazel runfiles directory
if [[ -n "${{RUNFILES_DIR:-}}" && -d "${{RUNFILES_DIR}}" ]]; then
  RF="${{RUNFILES_DIR}}"
elif [[ -d "$0.runfiles" ]]; then
  RF="$0.runfiles"
else
  echo "error: unable to locate Bazel runfiles directory" >&2
  exit 1
fi

OCI_PUSH="${{RF}}/{oci_push_rloc}"
HELM="${{RF}}/{helm_rloc}"
CHART_SRC="${{RF}}/{chart_dir_rloc}"
CHART_NAME="{chart_name}"
CHART_REGISTRY="{chart_registry}"
IMAGE_REPO="{image_repo}"
ALSO_TAG_LATEST="{also_tag_latest}"

DRY_RUN=false
IMAGE_ONLY=false
CHART_ONLY=false
VERSION=""

usage() {{
  cat <<EOF
Usage: bazel run //:{target_name} -- <semver> [options]

Example:
  bazel run //:{target_name} -- 0.3.1
  bazel run //:{target_name} -- 0.3.1 --dry-run

Options:
  --dry-run      Lint and package the chart and print push actions without pushing
  --no-latest    Skip pushing the :latest OCI image tag
  --image-only   Only push the OCI image
  --chart-only   Only lint, package, and push the Helm chart
  -h, --help     Show this help message
EOF
}}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dry-run)
      DRY_RUN=true
      shift
      ;;
    --no-latest)
      ALSO_TAG_LATEST="false"
      shift
      ;;
    --image-only)
      IMAGE_ONLY=true
      shift
      ;;
    --chart-only)
      CHART_ONLY=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      echo "error: unknown flag '$1'" >&2
      usage >&2
      exit 2
      ;;
    *)
      if [[ -z "$VERSION" ]]; then
        VERSION="$1"
      else
        echo "error: unexpected argument '$1'" >&2
        usage >&2
        exit 2
      fi
      shift
      ;;
  esac
done

if [[ -z "$VERSION" ]]; then
  usage >&2
  exit 2
fi

CHART_VERSION="${{VERSION#v}}"
IMAGE_TAG="v${{CHART_VERSION}}"

if [[ ! "$CHART_VERSION" =~ ^[0-9]+\\.[0-9]+\\.[0-9]+([+-].*)?$ ]]; then
  echo "error: version '$VERSION' does not look like semver (e.g. 0.3.1)" >&2
  exit 2
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

if [[ "$IMAGE_ONLY" != "true" ]]; then
  echo "=== 1. Linting & packaging Helm chart via hermetic rules_helm ($CHART_NAME:$CHART_VERSION) ==="
  # Copy chart out of read-only runfiles so helm lint/package operate on real files
  cp -R -L "$CHART_SRC" "$TMP_DIR/chart"
  chmod -R u+w "$TMP_DIR/chart"
  "$HELM" lint "$TMP_DIR/chart"
  "$HELM" package "$TMP_DIR/chart" \\
    --version "$CHART_VERSION" \\
    --app-version "$CHART_VERSION" \\
    --destination "$TMP_DIR/out"
  CHART_TGZ="$TMP_DIR/out/${{CHART_NAME}}-${{CHART_VERSION}}.tgz"
fi

if [[ "$CHART_ONLY" != "true" ]]; then
  TAG_ARGS=(--tag "$IMAGE_TAG")
  TAG_DESC="$IMAGE_TAG"
  if [[ "$ALSO_TAG_LATEST" == "true" ]]; then
    TAG_ARGS+=(--tag latest)
    TAG_DESC="$IMAGE_TAG + latest"
  fi
  echo "=== 2. Pushing linux/amd64 OCI image ($IMAGE_REPO:$TAG_DESC) ==="
  if [[ "$DRY_RUN" == "true" ]]; then
    echo "[dry-run] $OCI_PUSH ${{TAG_ARGS[*]}}"
  else
    RUNFILES_DIR="${{RF}}" "$OCI_PUSH" "${{TAG_ARGS[@]}}"
  fi
fi

if [[ "$IMAGE_ONLY" != "true" ]]; then
  echo "=== 3. Pushing OCI Helm chart ($CHART_REGISTRY/$CHART_NAME:$CHART_VERSION) ==="
  if [[ "$DRY_RUN" == "true" ]]; then
    echo "[dry-run] $HELM push $CHART_TGZ $CHART_REGISTRY"
  else
    "$HELM" push "$CHART_TGZ" "$CHART_REGISTRY"
  fi
fi

echo "=== Published cleanly! ==="
if [[ "$CHART_ONLY" != "true" ]]; then
  echo "  Image: ${{IMAGE_REPO}}:${{IMAGE_TAG}}"
fi
if [[ "$IMAGE_ONLY" != "true" ]]; then
  echo "  Chart: ${{CHART_REGISTRY}}/${{CHART_NAME}}:${{CHART_VERSION}}"
fi
""".format(
        oci_push_rloc = oci_push_rloc,
        helm_rloc = helm_rloc,
        chart_dir_rloc = chart_dir_rloc,
        chart_name = ctx.attr.chart_name,
        chart_registry = ctx.attr.chart_registry,
        image_repo = ctx.attr.image_repository,
        also_tag_latest = "true" if ctx.attr.also_tag_latest else "false",
        target_name = ctx.label.name,
    )

    ctx.actions.write(
        output = script,
        content = content,
        is_executable = True,
    )

    runfiles = ctx.runfiles(
        files = [oci_push_bin, helm_bin] + ctx.files.chart_files,
    ).merge(ctx.attr.oci_push[DefaultInfo].default_runfiles)

    return [
        DefaultInfo(
            executable = script,
            runfiles = runfiles,
        ),
    ]

release_publish = rule(
    implementation = _release_publish_impl,
    executable = True,
    doc = "Builds and pushes a versioned OCI image (via rules_oci) and Helm chart (via hermetic rules_helm toolchain).",
    attrs = {
        "oci_push": attr.label(
            mandatory = True,
            executable = True,
            cfg = "target",
            doc = "An oci_push target that publishes the container image.",
        ),
        "chart_files": attr.label_list(
            mandatory = True,
            allow_files = True,
            doc = "Source files of the Helm chart.",
        ),
        "chart_dir": attr.string(
            mandatory = True,
            doc = "Workspace-relative path to the Helm chart directory.",
        ),
        "chart_name": attr.string(
            mandatory = True,
            doc = "Name of the Helm chart (as declared in Chart.yaml).",
        ),
        "chart_registry": attr.string(
            mandatory = True,
            doc = "Target OCI Helm registry URL (e.g. oci://ghcr.io/org/charts).",
        ),
        "image_repository": attr.string(
            mandatory = True,
            doc = "Target OCI container repository (for summary output).",
        ),
        "also_tag_latest": attr.bool(
            default = True,
            doc = "Whether to also push the :latest tag by default.",
        ),
    },
    toolchains = [
        "@rules_helm//helm:toolchain_type",
    ],
)
