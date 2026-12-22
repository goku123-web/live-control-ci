#!/usr/bin/env bash
# Build the Micalys Live Control .deb reproducibly, inside the pinned
# container from build-linux/Dockerfile. Sibling of ../build-deb.sh: same
# payload build, but the environment (Ubuntu, apt's OpenCV/FFmpeg,
# /opt/pylon, Go toolchain) comes from build-linux/pins.env instead of
# whatever happens to be installed on this machine. See
# BUILD_REPRODUCIBLE.md (in this folder) for the flow.
# Usage: ./build-linux/build-deb-docker.sh
set -euo pipefail

# This script lives in build-linux/ — the repo root is one level up. Same
# live-control/ fallback as build-deb.sh, for workspace-root clones.
REPO="$(cd "$(dirname "$(readlink -f "$0")")/.." && pwd)"
if [ ! -f "$REPO/go.mod" ] && [ -f "$REPO/live-control/go.mod" ]; then
	REPO="$REPO/live-control"
fi

# shellcheck source=build-linux/pins.env
. "$REPO/build-linux/pins.env"
export DEB_MAINTAINER

PYLON_DIR="$REPO/build-linux/pylon"
BASELINE="$REPO/build-linux/baseline-libs.txt"
IMAGE="live-control-deb-builder:u24.04-go${GO_VERSION}-pylon${PYLON_VERSION}"

# Optional registry mode (the CI path, see .github/workflows/ and
# push-builder-image.sh): when DEB_BUILDER_IMAGE names an image already
# present locally (pulled from the registry), stages 1-2 are skipped —
# this machine needs neither the pylon tarball nor a local image build.
# The image's ingredients were checksum-verified when it was built and
# pushed, so nothing is lost but the redundant work.
BUILDER_IMAGE="${DEB_BUILDER_IMAGE:-}"
RUN_IMAGE="${BUILDER_IMAGE:-$IMAGE}"

say() { printf '\n=== %s ===\n' "$*"; }

if [ -n "$BUILDER_IMAGE" ]; then
	say "registry mode: $BUILDER_IMAGE"
	docker image inspect "$BUILDER_IMAGE" >/dev/null 2>&1 || {
		echo "FAIL: $BUILDER_IMAGE is not present locally." >&2
		echo "       docker pull it first (see .github/workflows/build-deb.yml)," >&2
		echo "       or unset DEB_BUILDER_IMAGE to build from build-linux/pylon/." >&2
		exit 1
	}
	echo "    tarball check + image build skipped (prebuilt image)"
else
	# ----------------------------------------------------------------------
	# 1 - verify the pylon tarball against pins.env before Docker runs
	# ----------------------------------------------------------------------
say "pins: pylon ${PYLON_VERSION}, go ${GO_VERSION}, base ${UBUNTU_IMAGE%%@*}"
if [ ! -f "$PYLON_DIR/$PYLON_TARBALL" ]; then
	echo "FAIL: $PYLON_DIR/$PYLON_TARBALL not found." >&2
	echo "       Put the exact installer recorded in build-linux/pins.env there" >&2
	echo "       (see build-linux/pylon/README.md)." >&2
	exit 1
fi
echo "$PYLON_SHA256  $PYLON_DIR/$PYLON_TARBALL" | sha256sum --check --quiet -
echo "    pylon tarball matches pins.env"

# --------------------------------------------------------------------------
# 2 - build the pinned image. Build context is third_party/pylon, NOT the
# repo root: the Dockerfile only COPYs the tarball, so dist/ and the
# source tree never travel to the daemon. Every layer is cached, so this
# is a no-op unless pins.env or the Dockerfile changed.
# --------------------------------------------------------------------------
say "docker image: $IMAGE"
docker build \
	--file "$REPO/build-linux/Dockerfile" \
	--build-arg UBUNTU_IMAGE="$UBUNTU_IMAGE" \
	--build-arg GO_VERSION="$GO_VERSION" \
	--build-arg GO_SHA256="$GO_SHA256" \
	--build-arg PYLON_TARBALL="$PYLON_TARBALL" \
	--build-arg PYLON_SHA256="$PYLON_SHA256" \
	--tag "$IMAGE" \
	"$PYLON_DIR"
fi

# --------------------------------------------------------------------------
# 3 - run the unchanged build-deb.sh inside the image. Two volumes carry
# the Go build + module caches across runs (without them every build
# re-downloads and re-compiles the world): named volumes by default, or
# host directories bind-mounted when GO_BUILD_CACHE_DIR /
# GO_MOD_CACHE_DIR are set — the CI path, where named volumes start
# empty on every ephemeral runner and the workflow keeps these warm
# with actions/cache. The container runs as root over a checkout owned
# by someone else (the laptop user, the CI runner), so git would refuse
# to touch /work ("dubious ownership") — the safe.directory line lets
# both `git describe` in build-deb.sh and Go's VCS stamping run. The
# trailing chown hands dist/ back to the invoking user.
# --------------------------------------------------------------------------
say "build .deb inside the pinned image"
# A leading ~ in the env values is expanded here — GitHub Actions
# doesn't expand it when passing env through.
GO_BUILD_CACHE="${GO_BUILD_CACHE_DIR:-}"
GO_MOD_CACHE="${GO_MOD_CACHE_DIR:-}"
GO_BUILD_CACHE="${GO_BUILD_CACHE/#\~/$HOME}"
GO_MOD_CACHE="${GO_MOD_CACHE/#\~/$HOME}"
if [ -n "$GO_BUILD_CACHE" ]; then mkdir -p "$GO_BUILD_CACHE"; fi
if [ -n "$GO_MOD_CACHE" ]; then mkdir -p "$GO_MOD_CACHE"; fi
GO_BUILD_CACHE="${GO_BUILD_CACHE:-live-control-go-build-cache}"
GO_MOD_CACHE="${GO_MOD_CACHE:-live-control-go-mod-cache}"
docker run --rm \
	--volume "$REPO":/work \
	--volume "$GO_BUILD_CACHE":/gc \
	--volume "$GO_MOD_CACHE":/gm \
	--workdir /work \
	--env GOCACHE=/gc \
	--env GOMODCACHE=/gm \
	--env DEB_MAINTAINER \
	"$RUN_IMAGE" \
	bash -c "git config --global --add safe.directory /work && bash build-deb.sh && chown -R $(id -u):$(id -g) dist"

# --------------------------------------------------------------------------
# 4 - drift check: the bundled library set must match the recorded
# baseline. Any apt/OpenCV/FFmpeg/pylon version change shows up here as
# a soname difference, even when the .deb still builds and runs.
# --------------------------------------------------------------------------
say "verify bundled libraries against baseline"
DEB="$(ls -t "$REPO"/dist/live-control_*_*.deb | head -1)"
CURRENT="$REPO/dist/bundled-libs.txt"
(cd "$REPO/dist" && LC_ALL=C ls lib | LC_ALL=C sort) >"$CURRENT"

if [ ! -f "$BASELINE" ]; then
	cp "$CURRENT" "$BASELINE"
	echo "    baseline created: $BASELINE ($(wc -l <"$BASELINE") libs)"
	echo "    review it once, then never delete it — every future build"
	echo "    is compared against this list."
else
	if ! DIFF="$(diff -u "$BASELINE" "$CURRENT")"; then
		echo "FAIL: bundled library set drifted from the baseline:" >&2
		echo "$DIFF" >&2
		echo "" >&2
		echo "If the change is intentional (you edited build-linux/pins.env):" >&2
		echo "    cp $CURRENT $BASELINE" >&2
		echo "If not: something changed under you — rebuild the image" >&2
		echo "    and compare versions before shipping this .deb." >&2
		exit 1
	fi
	echo "    no drift: $(wc -l <"$BASELINE") libs match the baseline"
fi

say "record checksum"
mkdir -p "$REPO/dist"
printf '%s  %s  (%s)\n' \
	"$(sha256sum "$DEB" | cut -d' ' -f1)" "$(basename "$DEB")" "$(date -Is)" \
	>>"$REPO/dist/deb-sha256s.txt"
tail -1 "$REPO/dist/deb-sha256s.txt"

say "done"
ls -lh "$DEB"
echo ""
echo "image:        $RUN_IMAGE"
echo "install:      cd $REPO/dist && sudo apt install ./$(basename "$DEB")"
echo "history:      dist/deb-sha256s.txt (one sha256 per build)"
