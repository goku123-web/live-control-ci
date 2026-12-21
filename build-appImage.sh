#!/usr/bin/env bash
# Build the single-file Micalys Live Control AppImage.
# Encodes EMBED_PLAN.md Step 4 (4.1-4.8) — see that doc for the reasoning.
# Usage: ./build-appimage.sh
set -euo pipefail

REPO="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
# go.mod/cmd/web/INPUT live in live-control/ when this script sits at
# the workspace root
if [ ! -f "$REPO/go.mod" ] && [ -f "$REPO/live-control/go.mod" ]; then
	REPO="$REPO/live-control"
fi
TOOL="$REPO/appimagetool-x86_64.AppImage"
APPDIR="$REPO/dist/live-control.AppDir"
OUT="$REPO/dist/Micalys-LiveControl-x86_64.AppImage"

say() { printf '\n=== %s ===\n' "$*"; }

cd "$REPO"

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
# cp -a keeps SONAME symlinks as symlinks; the old `cp -L` stored every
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

say "4.3 - INPUT template"
rm -rf dist/INPUT
cp -r INPUT dist/

say "4.5/4.7 - assemble AppDir (fresh)"
rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin/lib" "$APPDIR/usr/share/applications" "$APPDIR/usr/share/icons"
cp dist/live-control "$APPDIR/usr/bin/"
cp -r dist/lib/* "$APPDIR/usr/bin/lib/"
cp -r dist/INPUT "$APPDIR/usr/bin/"
cp web/images/logo512.png "$APPDIR/usr/share/icons/live-control.png"

cat > "$APPDIR/usr/share/applications/live-control.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Micalys Live Control
Exec=live-control
Icon=live-control
Categories=Science;
Comment=Live microscope control and remote access
EOF

# appimagetool aborts unless these also exist at the AppDir root
cp "$APPDIR/usr/share/applications/live-control.desktop" "$APPDIR/"
cp "$APPDIR/usr/share/icons/live-control.png" "$APPDIR/"

say "4.6 - AppRun launcher"
# LD_LIBRARY_PATH: rpath only covers direct deps; this covers the rest.
# INPUT_FOLDER: the AppImage is read-only but the app writes into INPUT.
cat > "$APPDIR/AppRun" <<'EOF'
#!/bin/bash
HERE="$(dirname "$(readlink -f "$0")")"
export LD_LIBRARY_PATH="$HERE/usr/bin/lib:$LD_LIBRARY_PATH"
# GenTL producers (camera discovery) — pylon also finds them next to
# libpylonbase via its own $ORIGIN rpath; this makes it explicit.
export GENICAM_GENTL64_PATH="$HERE/usr/bin/lib/gentlproducer/gtl${GENICAM_GENTL64_PATH:+:$GENICAM_GENTL64_PATH}"
export INPUT_FOLDER="$HOME/.local/share/live-control/INPUT"
mkdir -p "$INPUT_FOLDER"
cp -rn "$HERE/usr/bin/INPUT/." "$INPUT_FOLDER/" 2>/dev/null
exec "$HERE/usr/bin/live-control" "$@"
EOF
chmod +x "$APPDIR/AppRun"

say "4.8 - appimagetool"
if [ ! -x "$TOOL" ]; then
	echo "appimagetool not found - downloading from official releases..."
	curl -L --fail -o "$TOOL" \
		https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage
	chmod +x "$TOOL"
fi
"$TOOL" "$APPDIR" "$OUT"

say "done"
ls -lh "$OUT"
echo ""
echo "release reminders:"
echo "  - build glibc: $(ldd --version | head -1)"
echo "    (binary refuses to run on Linuxes OLDER than this; newer is fine)"
echo "  - clean-machine test still required (EMBED_PLAN 4.9)"
echo "  - install notes for users: dialout group for the stage,"
echo "    Basler Pylon once for camera machines, libfuse2 on Ubuntu 22.04+"
