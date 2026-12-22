#!/usr/bin/env bash
# Push the pinned builder image to a container registry — the one-time
# (or on-pins-change) setup step for CI. The GitHub Actions workflow
# pulls this image instead of building it, so the 981 MB pylon tarball
# never touches CI. See BUILD_REPRODUCIBLE.md §12.
#
# Usage:   ./build-linux/push-builder-image.sh ghcr.io/<owner>
# Before:  docker login ghcr.io   (PAT with write:packages)
set -euo pipefail

REPO="$(cd "$(dirname "$(readlink -f "$0")")/.." && pwd)"
if [ ! -f "$REPO/go.mod" ] && [ -f "$REPO/live-control/go.mod" ]; then
	REPO="$REPO/live-control"
fi

# shellcheck source=build-linux/pins.env
. "$REPO/build-linux/pins.env"

REGISTRY="${1:?usage: push-builder-image.sh <registry[/namespace]>  (e.g. ghcr.io/medprimetech)}"
TAG="u24.04-go${GO_VERSION}-pylon${PYLON_VERSION}"
LOCAL="live-control-deb-builder:${TAG}"
REMOTE="${REGISTRY%/}/live-control-deb-builder:${TAG}"

say() { printf '\n=== %s ===\n' "$*"; }

say "verify the pylon tarball against pins.env"
PYLON_DIR="$REPO/build-linux/pylon"
if [ ! -f "$PYLON_DIR/$PYLON_TARBALL" ]; then
	echo "FAIL: $PYLON_DIR/$PYLON_TARBALL not found." >&2
	exit 1
fi
echo "$PYLON_SHA256  $PYLON_DIR/$PYLON_TARBALL" | sha256sum --check --quiet -
echo "    pylon tarball matches pins.env"

say "build $LOCAL"
# Same invocation as build-deb-docker.sh stage 2 — keep the two copies
# in sync (same convention as build-deb.sh / build-appImage.sh).
docker build \
	--file "$REPO/build-linux/Dockerfile" \
	--build-arg UBUNTU_IMAGE="$UBUNTU_IMAGE" \
	--build-arg GO_VERSION="$GO_VERSION" \
	--build-arg GO_SHA256="$GO_SHA256" \
	--build-arg PYLON_TARBALL="$PYLON_TARBALL" \
	--build-arg PYLON_SHA256="$PYLON_SHA256" \
	--tag "$LOCAL" \
	"$PYLON_DIR"

say "push $REMOTE"
docker tag "$LOCAL" "$REMOTE"
docker push "$REMOTE"

say "done"
cat <<NOTE
Pushed. For CI to use it:
  1. On GitHub: link the package to the repo
     (package page → Package settings → Add repository),
     so the workflow's GITHUB_TOKEN may pull it.
  2. The workflow pulls exactly this tag — if you change pins.env,
     rerun this script to push the new tag.
NOTE
