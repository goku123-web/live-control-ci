#!/usr/bin/env bash
# Build the Micalys Live Control .deb package.
# Sibling of build-appImage.sh — same binary and the same library
# closure, different container: an installable Debian package instead
# of a portable single file. See BUILD_DEB.md for the full walkthrough.
# Usage: ./build-deb.sh
set -euo pipefail

REPO="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
# go.mod/cmd/web/INPUT live in live-control/ when this script sits at
# the workspace root
if [ ! -f "$REPO/go.mod" ] && [ -f "$REPO/live-control/go.mod" ]; then
	REPO="$REPO/live-control"
fi
DIST="$REPO/dist"
STAGE="$DIST/deb/live-control"
ARCH="$(dpkg --print-architecture 2>/dev/null || echo amd64)"

# Debian version strings may not contain '-': v1.2-3-gabc-dirty →
# v1.2+3.gabc.dirty (first '-' becomes the '+', the rest become dots).
VERSION="${DEB_VERSION:-$(git -C "$REPO" describe --tags --always --dirty 2>/dev/null | sed 's/-/+/; s/-/./g' || true)}"
VERSION="${VERSION:-1.0.0}"
# …and must start with a digit: a bare commit hash gets a 0.0.0+ prefix.
case "$VERSION" in
[0-9]*) ;;
*) VERSION="0.0.0+$VERSION" ;;
esac
MAINTAINER="${DEB_MAINTAINER:-$(git -C "$REPO" config user.name) <$(git -C "$REPO" config user.email)>}"
OUT="$DIST/live-control_${VERSION}_${ARCH}.deb"

say() { printf '\n=== %s ===\n' "$*"; }

cd "$REPO"

# --------------------------------------------------------------------------
# Steps 4.1 + 4.2 are byte-for-byte the same as build-appImage.sh — the
# container differs, the payload must not. Keep the two copies in sync
# (or extract into a shared script when a third container shows up).
# --------------------------------------------------------------------------

say "4.1 - build with \$ORIGIN rpath"
mkdir -p dist
go build -trimpath -ldflags '-r $ORIGIN/lib' -o dist/live-control ./cmd
if ! readelf -d dist/live-control | grep -q '\$ORIGIN/lib'; then
	echo "FAIL: RUNPATH is missing \$ORIGIN/lib" >&2
	exit 1
fi
echo "RUNPATH ok: $(readelf -d dist/live-control | grep RUNPATH)"

say "4.2 - collect library closure"
rm -rf dist/lib
mkdir -p dist/lib

# Curated pylon runtime (the old script copied ALL of /opt/pylon/lib —
# 1.4 GB). The app is headless and grabs through the C API, so it needs
# the C-API chain, the four transport layers (usb, gige, gtc, and
# camemu — the app sets PYLON_CAMEMU=1), log4cpp (dlopened by name) and
# the GenTL producer dir. Deliberately excluded (pylon 9 sizes):
#   pylonCXP/                    958M CoaXPress transport + firmware
#   pylondataprocessingplugins/  173M Data Processing vTools
#   Qt/                          120M Qt for the pylon GUI tools
#   pylonviewer/                  24M pylon Viewer app
#   dataprocessingpluginsb/       16M Data Processing plugins
#   libpylonutilitypcl*           9.4M PCL point clouds (3D cameras)
#   libPylonDataProcessing*             Data Processing suite
# Nothing shipped here links or dlopens any of those (checked: ldd over
# libpylonc + all four TLs touches only the GenApi stack). If a CXP or
# 3D camera is ever added, revisit this list.
# cp -a keeps SONAME symlinks as symlinks; `cp -L` would store every
# .so / .so.N / .so.N.M triple as three full-size files.
for f in /opt/pylon/lib/*.so*; do
	case "$(basename "$f")" in
	libpylonutilitypcl* | libPylonDataProcessing*) continue ;;
	esac
	cp -a "$f" dist/lib/
done
cp -a /opt/pylon/lib/gentlproducer dist/lib/
echo "    pylon runtime: $(ls dist/lib | wc -l) files, $(du -sh dist/lib | cut -f1)"

# Non-glibc deps of the binary itself. Names the pylon copy already
# placed are skipped so their symlinks survive instead of being
# replaced by dereferenced copies.
ldd dist/live-control | awk '/=> \// {print $3}' \
	| grep -v -E '/(libc|libm|libpthread|libdl|librt|libresolv)\.so|/ld-linux' \
	| sort -u | while read -r lib; do
		[ -e "dist/lib/$(basename "$lib")" ] || cp -L "$lib" dist/lib/
	done
MISSING="$(ldd dist/live-control | grep -c 'not found' || true)"
if [ "$MISSING" != "0" ]; then
	echo "FAIL: $MISSING unresolved libraries" >&2
	exit 1
fi

# Close the bundle: walk ldd over EVERYTHING in lib/ — including the
# runtime-loaded pylon modules, whose own deps (libgxapi, libuxapi…)
# never appear in ldd-on-the-binary. Without them PylonInitialize
# throws at startup on machines without /opt/pylon. Repeat until a
# full pass adds nothing new.
pass=1
while :; do
	added=0
	for f in dist/lib/*.so* dist/lib/gentlproducer/gtl/*.cti; do
		[ -e "$f" ] || continue
		while read -r lib; do
			[ -e "dist/lib/$(basename "$lib")" ] && continue
			cp -L "$lib" dist/lib/
			added=1
		done < <(LD_LIBRARY_PATH="$PWD/dist/lib" ldd "$f" 2>/dev/null \
			| awk '/=> \// {print $3}' \
			| grep -v -E '/(libc|libm|libpthread|libdl|librt|libresolv)\.so|/ld-linux')
	done
	[ "$added" = "0" ] && break
	pass=$((pass + 1))
done
echo "bundle closed after $pass pass(es): $(ls dist/lib | wc -l) files"

# --------------------------------------------------------------------------
# Everything below is .deb specific.
# --------------------------------------------------------------------------

say "stage the package tree"
rm -rf "$DIST/deb"
mkdir -p "$STAGE/DEBIAN" \
	"$STAGE/opt/live-control/lib" \
	"$STAGE/usr/bin" \
	"$STAGE/usr/share/applications" \
	"$STAGE/usr/share/icons/hicolor/512x512/apps"
# /opt/live-control: the app ships private copies of pylon/OpenCV/FFmpeg
# libraries — /opt is the FHS-sanctioned home for self-contained add-on
# software, and keeps our libs out of the system library path (where
# they would clash with distro packages).
cp dist/live-control "$STAGE/opt/live-control/"
cp -r dist/lib/. "$STAGE/opt/live-control/lib/"
cp -r INPUT "$STAGE/opt/live-control/"
cp web/images/logo512.png "$STAGE/usr/share/icons/hicolor/512x512/apps/live-control.png"

say "DEBIAN/control"
# Highest GLIBC_x.y symbol version referenced by the binary or any
# bundled lib. This turns the AppImage flow's "glibc reminder" printout
# into an enforced dependency: apt refuses to install on systems whose
# libc6 is too old instead of letting the app crash at startup.
GLIBC_MIN="$({ objdump -T dist/live-control; objdump -T dist/lib/*.so*; } 2>/dev/null \
	| grep -o 'GLIBC_[0-9][0-9.]*' | sort -uV | tail -1 | sed 's/^GLIBC_//' || true)"
GLIBC_MIN="${GLIBC_MIN:-2.17}"
echo "    highest referenced glibc: $GLIBC_MIN"

cat > "$STAGE/DEBIAN/control" <<EOF
Package: live-control
Version: $VERSION
Section: science
Priority: optional
Architecture: $ARCH
Maintainer: $MAINTAINER
Depends: libc6 (>= $GLIBC_MIN)
Description: Micalys Live Control - live microscope control and remote access
 Desktop application for microscope stage and Basler camera control with
 browser-based remote access and live streaming. Bundles the Basler Pylon
 runtime, OpenCV and FFmpeg privately under /opt/live-control.
EOF

say "DEBIAN/postinst"
# Runs once after installation (as root). Kept deliberately harmless:
# every integration step is optional (|| true) so the install never
# fails on minimal systems without desktop tooling.
cat > "$STAGE/DEBIAN/postinst" <<'EOF'
#!/bin/bash
set -e
command -v update-desktop-database >/dev/null 2>&1 &&
	update-desktop-database -q /usr/share/applications || true
command -v gtk-update-icon-cache >/dev/null 2>&1 &&
	gtk-update-icon-cache -qft /usr/share/icons/hicolor || true
cat <<'NOTE'
Micalys Live Control installed.

One-time machine setup still needed:
  - microscope stage (serial port): add your user to the dialout group
      sudo usermod -aG dialout "$USER"
    then log out and back in.
  - Basler USB cameras need pylon's udev rule. The package bundles the
    pylon libraries, but not udev rules — install Basler pylon once
    (https://www.baslerweb.com) on camera machines.
NOTE
EOF
chmod 755 "$STAGE/DEBIAN/postinst"

say "usr/bin launcher"
# The deb's counterpart of the AppImage's AppRun: same environment
# (library path, GenTL producers, writable INPUT copy in $HOME) so the
# payload behaves identically in both containers.
cat > "$STAGE/usr/bin/live-control" <<'EOF'
#!/bin/bash
DIR=/opt/live-control
export LD_LIBRARY_PATH="$DIR/lib:$LD_LIBRARY_PATH"
# GenTL producers (camera discovery)
export GENICAM_GENTL64_PATH="$DIR/lib/gentlproducer/gtl${GENICAM_GENTL64_PATH:+:$GENICAM_GENTL64_PATH}"
# /opt is root-owned and read-only for users; the app writes into INPUT,
# so it gets a writable copy in $HOME, seeded from the pristine template.
export INPUT_FOLDER="${INPUT_FOLDER:-$HOME/.local/share/live-control/INPUT}"
mkdir -p "$INPUT_FOLDER"
cp -rn "$DIR/INPUT/." "$INPUT_FOLDER/" 2>/dev/null
exec "$DIR/live-control" "$@"
EOF
chmod 755 "$STAGE/usr/bin/live-control"

say "desktop entry"
cat > "$STAGE/usr/share/applications/live-control.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Micalys Live Control
Exec=live-control
Icon=live-control
Categories=Science;
Comment=Live microscope control and remote access
EOF

say "dpkg-deb"
command -v dpkg-deb >/dev/null || {
	echo "FAIL: dpkg-deb not found - build this on a Debian-family system" >&2
	exit 1
}
# --root-owner-group records root:root ownership in the package without
# needing sudo or fakeroot to build. Normalize modes first (Debian
# policy: 644 files / 755 dirs), so the builder's umask can't leak into
# the package; exec bits only where they belong.
find "$STAGE" -type d -exec chmod 755 {} +
find "$STAGE" -type f -exec chmod 644 {} +
chmod 755 "$STAGE/DEBIAN/postinst" \
	"$STAGE/usr/bin/live-control" \
	"$STAGE/opt/live-control/live-control"
# zstd, not xz: builds and unpacks several times faster at ~8% size
# cost — the xz variant spent 30-60s of every CI run compressing.
dpkg-deb --root-owner-group -Zzstd --build "$STAGE" "$OUT"

say "done"
ls -lh "$OUT"
echo ""
echo "install:      cd $DIST && sudo apt install ./$(basename "$OUT")"
echo "verify:       dpkg -L live-control | less    (installed file list)"
echo "run:          live-control                    (or the app menu entry)"
echo "uninstall:    sudo apt remove live-control"
echo "note:         dist/ is shared with build-appImage.sh - rebuilding"
echo "              either script refreshes dist/live-control + dist/lib"
