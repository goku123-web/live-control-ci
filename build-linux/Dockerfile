# Build container for the live-control .deb — the pinned environment
# that makes build-deb.sh reproducible. See BUILD_REPRODUCIBLE.md.
#
# Every version comes in as a build-arg from build-linux/pins.env (passed by
# build-deb-docker.sh). Never hardcode a version here: pins.env is the
# single source of truth, and each ingredient below is checksum-verified
# so a corrupted or re-downloaded "current" artifact fails the image
# build instead of quietly changing the .deb.

ARG UBUNTU_IMAGE
FROM ${UBUNTU_IMAGE}

ARG GO_VERSION
ARG GO_SHA256
ARG PYLON_TARBALL
ARG PYLON_SHA256

ENV DEBIAN_FRONTEND=noninteractive

# Toolchain and headers the Go build and build-deb.sh need:
#   build-essential  gcc for cgo (gocv, fyne's glfw) + make
#   binutils         readelf (RUNPATH check) + objdump (GLIBC_MIN scan)
#   dpkg-dev, xz-utils  dpkg-deb itself
#   ca-certificates  TLS roots for curl (Go toolchain download)
#   libopencv-dev    gocv links via pkg-config opencv4; the same install
#                    supplies the FFmpeg runtime libs the bundle closure
#                    picks up through libopencv_videoio
#   libgl1-mesa-dev, xorg-dev  fyne's glfw cgo (X11/GL headers)
#   libwayland-dev, libxkbcommon-dev, libxkbcommon-x11-dev
#                    glfw also compiles its Wayland backend — without
#                    these headers the cgo build dies in wl_platform.h
#   libusb-1.0-0     pylon USB transport runtime
# Versions of all of the above are frozen by the digest-pinned base.
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
        build-essential \
        binutils \
        dpkg-dev \
        file \
        git \
        curl \
        ca-certificates \
        xz-utils \
        pkg-config \
        libopencv-dev \
        libgl1-mesa-dev \
        xorg-dev \
        libwayland-dev \
        libxkbcommon-dev \
        libxkbcommon-x11-dev \
        libusb-1.0-0 \
 && rm -rf /var/lib/apt/lists/*

# Basler pylon SDK — verify the tarball against pins.env, then install
# the pylon deb with apt (not dpkg -i) so its runtime dependencies
# resolve from the frozen apt universe. It lands in /opt/pylon, exactly
# where build-deb.sh expects it. The tarball extracts its debs at the
# top level (no wrapping directory); find picks the pylon deb by name,
# deliberately skipping the bundled codemeter licensing deb — nothing
# the .deb ships comes from outside /opt/pylon/lib.
COPY ${PYLON_TARBALL} /tmp/pylon.tar.gz
RUN echo "${PYLON_SHA256}  /tmp/pylon.tar.gz" | sha256sum --check - \
 && mkdir --parents /tmp/pylon-debs \
 && tar --extract --gzip --file /tmp/pylon.tar.gz --directory /tmp/pylon-debs \
 && apt-get update \
 && apt-get install --yes "$(find /tmp/pylon-debs -name 'pylon_*.deb')" \
 && rm -rf /tmp/pylon.tar.gz /tmp/pylon-debs /var/lib/apt/lists/*

# Go toolchain — checksum-verified official tarball. GOTOOLCHAIN=local
# forbids go from auto-downloading a different toolchain if go.mod's
# directive ever moves ahead of the pin.
RUN curl --fail --location --silent --show-error \
        "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
        --output /tmp/go.tgz \
 && echo "${GO_SHA256}  /tmp/go.tgz" | sha256sum --check - \
 && tar --extract --gzip --file /tmp/go.tgz --directory /usr/local \
 && rm /tmp/go.tgz
ENV PATH=/usr/local/go/bin:${PATH}
ENV GOTOOLCHAIN=local

# The source tree is bind-mounted here at run time; caches live in
# named volumes (see build-deb-docker.sh).
WORKDIR /work
