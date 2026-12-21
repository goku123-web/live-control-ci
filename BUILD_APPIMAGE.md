# `build-appImage.sh` — how the AppImage build works

This doc explains [`build-appImage.sh`](build-appImage.sh) line by line:
what each step does, **why** it exists, and **what breaks** when you skip it.
Read it once and the script stops looking like magic.

> Sibling flows: [`build-deb.sh`](build-deb.sh) → [`BUILD_DEB.md`](BUILD_DEB.md)
> (same payload, Debian-package container — with an AppImage-vs-deb
> comparison of when to ship which) and [`build-exe.ps1`](build-exe.ps1) →
> [`BUILD_EXE.md`](BUILD_EXE.md) (same payload for Windows, portable-ZIP
> container, built natively on Windows).

---

## 1. What the script produces

A single portable file:

```
Micalys-LiveControl-x86_64.AppImage   (~148 MB)
```

that runs on a clean Linux machine **without** Go, OpenCV, FFmpeg or the
Basler Pylon SDK installed. Double-click it (or execute it) and the whole
application — web UI, microscope stage, Basler camera, streaming — works.

The app is a **Go binary with cgo**: parts of it are C/C++ libraries
linked at load time:

| Link | Used for |
|---|---|
| `libpylonc` (Basler Pylon C API) | camera control & frame grabbing |
| OpenCV (`core/imgproc/imgcodecs/videoio/…`) | image processing |
| FFmpeg (`libavcodec/libavutil/libswscale`) | H.264 streaming |
| Fyne / OpenGL (`libGL`, `libwayland-client`) | desktop GUI |

Dynamic libraries live in files like `libpylonc.so.10`. A normal Linux
install finds them via `ldconfig` paths (`/opt/pylon/lib`, `/usr/lib/…`).
A clean machine doesn't have them — **the whole point of the script is to
collect every library the app needs and pack it inside the AppImage.**

> AppImage in one sentence: a read-only squashfs filesystem (the *AppDir*)
> glued to a small runtime that mounts it and executes an `AppRun` script
> inside it. Everything the app needs must already be in that filesystem.

---

## 2. Mind map — the complete workflow

```text
build-appImage.sh
│
├── [0] SETUP  — find the source dir
│     └── script may sit in repo root OR inside live-control/
│         → REPO = dir that contains go.mod
│
├── [4.1] BUILD THE BINARY
│     ├── go build -ldflags '-r $ORIGIN/lib'
│     │     └── bakes RUNPATH "$ORIGIN/lib" into the ELF
│     └── VERIFY with readelf  ── FAIL → abort (bad toolchain flags)
│
├── [4.2] COLLECT LIBRARY CLOSURE  →  dist/lib/
│     │
│     ├── (a) curated pylon runtime          ← ~57 MB, hand-picked
│     │      ├── all flat /opt/pylon/lib/*.so*  EXCEPT:
│     │      │     libpylonutilitypcl*, libPylonDataProcessing*
│     │      └── gentlproducer/  (GenTL .cti producers)
│     │      ✂ EXCLUDED DIRS: pylonCXP (958M), Qt (120M),
│     │        pylondataprocessingplugins (173M), pylonviewer (24M),
│     │        dataprocessingpluginsb (16M)   ← old script shipped 1.4 GB
│     │
│     ├── (b) ldd on the binary → copy every non-glibc dep
│     │      (OpenCV, FFmpeg, libGL, …)      ← ~300 MB
│     │
│     ├── (c) VERIFY: ldd reports no "not found"  ── FAIL → abort
│     │
│     └── (d) FIXPOINT WALK: ldd EVERYTHING already in dist/lib
│            (with LD_LIBRARY_PATH=dist/lib), copy missing deps,
│            repeat until a full pass adds nothing new
│            ← catches deps of pylon's dlopen'd modules (gxapi, uxapi)
│
├── [4.3] INPUT TEMPLATE  →  dist/INPUT/
│     └── app's writeable data folder ships as a fresh template
│
├── [4.5/4.7] ASSEMBLE AppDir  →  dist/live-control.AppDir/
│     ├── usr/bin/live-control        (the binary)
│     ├── usr/bin/lib/                (all of dist/lib)
│     ├── usr/bin/INPUT/              (template)
│     ├── usr/share/{applications,icons}/  (desktop integration)
│     ├── live-control.desktop + icon at AppDir ROOT  ← appimagetool demands it
│     └── AppRun  (see 4.6)
│
├── [4.6] AppRun LAUNCHER  (written by the script, runs at AppImage start)
│     ├── export LD_LIBRARY_PATH=…/usr/bin/lib
│     ├── export GENICAM_GENTL64_PATH=…/gentlproducer/gtl
│     ├── INPUT_FOLDER=$HOME/.local/share/live-control/INPUT
│     │     └── copy template there (AppImage itself is READ-ONLY)
│     └── exec usr/bin/live-control "$@"
│
├── [4.8] appimagetool  →  squash the AppDir into the .AppImage
│     └── downloaded from official releases if missing
│
└── [DONE] reminders: glibc version, clean-machine test, dialout, libfuse2
```

Pipeline view (one screen):

```text
        go build ──► dist/live-control
                        │ ldd
                        ▼
/opt/pylon/lib ──curate──► dist/lib ◄──copy deps── /usr/lib/x86_64-linux-gnu
                             │  ▲
                             │  └── fixpoint: ldd each lib, add missing, repeat
                             ▼
INPUT/ ──────────────────► dist/live-control.AppDir/usr/bin/{,lib/,INPUT/}
web/images/logo512.png ──► AppDir icon + desktop file + AppRun
                             │
                             ▼
                      appimagetool ──► Micalys-LiveControl-x86_64.AppImage
```

---

## 3. Step-by-step: what, why, and what happens if you skip it

### [0] Path setup — `REPO` detection

```bash
REPO="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
if [ ! -f "$REPO/go.mod" ] && [ -f "$REPO/live-control/go.mod" ]; then
	REPO="$REPO/live-control"
fi
```

**What:** resolve the directory that holds `go.mod`, `cmd/`, `web/`, `INPUT/`.
`readlink -f "$0"` follows symlinks so the script works however it's invoked.

**Why:** every later path (`dist/`, `appimagetool`, `web/images/…`) anchors
to `REPO`; the script can sit at the workspace root or inside `live-control/`.

**If skipped / hardcoded wrong:** `go: go.mod file not found` — the build
dies in step 4.1 even though the source tree is fine.

---

### [4.1] Build with `$ORIGIN` rpath

```bash
go build -trimpath -ldflags '-r $ORIGIN/lib' -o dist/live-control ./cmd
readelf -d dist/live-control | grep -q '\$ORIGIN/lib'   # verification
```

**What:** compile the binary with `RUNPATH = $ORIGIN/lib`.
`$ORIGIN` is a loader keyword meaning *"the directory containing this ELF
file"* — so the binary always looks for its libraries in a `lib/` folder
**next to itself**, wherever it was copied.

**Why:**
- In `dist/`: `dist/live-control` + `dist/lib/` → runs standalone for
  quick testing, no env vars needed.
- In the AppDir: `usr/bin/live-control` + `usr/bin/lib/` → same trick.
- `-trimpath` strips absolute build paths from the binary (reproducible,
  no home-dir leaks).

**If skipped:** the binary still runs on the **build** machine (system
`ldconfig` finds `/opt/pylon/lib`), so you notice nothing — until a clean
machine shows:

```text
error while loading shared libraries: libpylonc.so.10:
cannot open shared object file: No such file or directory
```

(The `AppRun` sets `LD_LIBRARY_PATH` as a second net, but the rpath is
what makes the binary testable outside the AppImage and is verified
explicitly — the `readelf` check turns "silently wrong link flags" into
a hard build failure.)

---

### [4.2a] Curated pylon runtime

```bash
for f in /opt/pylon/lib/*.so*; do
	case "$(basename "$f")" in
	libpylonutilitypcl* | libPylonDataProcessing*) continue ;;
	esac
	cp -a "$f" dist/lib/
done
cp -a /opt/pylon/lib/gentlproducer dist/lib/
```

**What:** copy the pylon libraries the app actually uses — nothing more.

**Why pylon needs special treatment:** at `PylonInitialize()` pylon
**`dlopen`s its transport layers by name** (files like
`libpylon_TL_usb.so`). `ldd` on our binary can never see those — they
are loaded at runtime, not linked. So the script must copy them manually:

| Kept | Purpose |
|---|---|
| `libpylonc.so` + GenApi stack (`libGenApi`, `libGCBase`, `libXmlParser`, `libMathParser`, `libNodeMapData`, `libLog`) | the C API the Go code calls |
| `libpylon_TL_usb.so` → pulls `libuxapi` | USB3 Vision cameras |
| `libpylon_TL_gige.so` → pulls `libgxapi` | GigE Vision cameras |
| `libpylon_TL_gtc.so` | GenTL consumer transport |
| `libpylon_TL_camemu.so` | **mandatory** — `internal/camera/basler/camera.go` sets `PYLON_CAMEMU=1`, enabling the camera emulator |
| `liblog4cpp…so` | dlopen'd by name for pylon logging |
| `gentlproducer/gtl/*.cti` | GenTL producers for device discovery (found via `GENICAM_GENTL64_PATH`) |

**What is deliberately NOT shipped** (this is the size fix — the old
script copied all of `/opt/pylon/lib`, **1.4 GB**, producing a **579 MB**
AppImage; now it's ~57 MB of pylon):

| Excluded | Size | Why it's not needed |
|---|---|---|
| `pylonCXP/` | 958 MB | CoaXPress transport + firmware files — only for CXP frame-grabber hardware |
| `pylondataprocessingplugins/` | 173 MB | pylon Data Processing "vTools" — this app processes frames in Go/OpenCV |
| `Qt/` | 120 MB | Qt libraries for pylon's *GUI tools* (Viewer) |
| `pylonviewer/` | 24 MB | the pylon Viewer application itself |
| `dataprocessingpluginsb/` | 16 MB | more Data Processing plugins |
| `libpylonutilitypcl*` | 9.4 MB | PCL point clouds — 3D (blaze) cameras only |
| `libPylonDataProcessing*` | ~6 MB | Data Processing suite core |

Safety of this list was verified two ways: `ldd` over every kept library
touches only the GenApi stack, and a full startup test of the trimmed
AppImage (camera init + server start) matched the untrimmed run exactly.
**If a CXP or 3D camera is ever added, revisit the exclusion list.**

**Why `cp -a` and not `cp -L`:** pylon ships SONAME symlink chains
`libpylonbase.so → libpylonbase.so.12 → libpylonbase.so.12.3.0`.
`cp -L` (dereference) stored each chain as **three full-size copies**
(3 × 20 MB for pylonbase alone). `cp -a` preserves the symlinks.

**If this whole step is skipped:** on any machine without `/opt/pylon`
installed the app dies at startup with
`camera initialization failed: Pylon initialization failed`.

**If only the exclusions are removed (old behaviour):** everything still
*works* — the AppImage is just 579 MB instead of 148 MB. That's what made
the bloat so easy to miss.

---

### [4.2b] Direct dependencies of the binary

```bash
ldd dist/live-control | awk '/=> \// {print $3}' \
	| grep -v -E '/(libc|libm|libpthread|libdl|librt|libresolv)\.so|/ld-linux' \
	| sort -u | while read -r lib; do
		[ -e "dist/lib/$(basename "$lib")" ] || cp -L "$lib" dist/lib/
	done
```

**What:** ask the loader which libraries the binary needs (`ldd`), copy
each one into `dist/lib` — **except glibc-family** (`libc`, `libm`,
`libpthread`, `libdl`, `librt`, `ld-linux`).

**Why glibc is excluded — the one rule you must never break:**
glibc must stay in sync with the host's kernel interface and the dynamic
loader itself. Bundling a second glibc causes crashes that look random
(`dlopen` of NSS modules, symbol version mismatches). Instead:
- build on the **oldest** distro you intend to support, and
- let each target machine use **its own** glibc (always present).

The `grep -v` whitelist is what implements that rule. Names the pylon
copy already placed are skipped (`[ -e … ] ||`) so symlink structure
survives instead of being overwritten by dereferenced copies.

**If skipped:** the clean machine fails before a single line of Go runs:

```text
dist/live-control: error while loading shared libraries: libopencv_core.so.406:
cannot open shared object file
```

**If the glibc filter is removed:** the AppImage "works" on the build
machine and breaks unpredictably on other distros — the classic
self-inflicted AppImage bug.

---

### [4.2c] The "not found" verification

```bash
MISSING="$(ldd dist/live-control | grep -c 'not found' || true)"
[ "$MISSING" = "0" ] || { echo "FAIL: $MISSING unresolved libraries"; exit 1; }
```

**Why:** catch a broken environment *at build time*. If the build machine
itself has a missing dev library, something is wrong upstream — better to
abort than ship a broken bundle.

**If skipped:** broken builds surface only on the clean-machine test, days
later, with far less context.

---

### [4.2d] The fixpoint walk — closing the bundle

```bash
while :; do
	added=0
	for f in dist/lib/*.so* dist/lib/gentlproducer/gtl/*.cti; do
		while read -r lib; do
			[ -e "dist/lib/$(basename "$lib")" ] || { cp -L "$lib" dist/lib/; added=1; }
		done < <(LD_LIBRARY_PATH="$PWD/dist/lib" ldd "$f" …)
	done
	[ "$added" = "0" ] && break
done
```

**What:** run `ldd` on **every file already in `dist/lib`** (not just the
binary), copy anything still missing, and **repeat until a full pass adds
nothing new** (hence *fixpoint*).

**Why this must be a loop:** each newly copied library has dependencies of
its own. Example chain that only this walk discovers:

```text
binary ──► libpylonc.so ──► libpylonbase.so ─(dlopen)──► libpylon_TL_gige.so
                                                                │ NEEDED
                                                                ▼
                                                        libgxapi.so.16   ← invisible
                                                                           to ldd-on-binary
```

`libgxapi`/`libuxapi` never appear in `ldd` of the binary or of
`libpylonc` — they are dependencies of modules pylon loads at *runtime*.
Without the walk they'd be missing from the bundle.

**Why `LD_LIBRARY_PATH="$PWD/dist/lib"` in the ldd call:** it makes `ldd`
resolve the way the final AppImage will, so "already satisfied" means
"satisfied from *our* bundle", not "satisfied by /opt/pylon on this
dev machine".

**If skipped:** the trap is nasty — everything works **on the dev
machine** (its `/opt/pylon/lib` quietly fills the gap), then
`PylonInitialize` throws on clean machines at first camera access.

---

### [4.3] INPUT template

```bash
rm -rf dist/INPUT && cp -r INPUT dist/
```

**What:** `INPUT/` in the repo is the app's data/config template.

**Why:** the app **writes** into its INPUT folder at runtime
(overview scans, session data). The AppImage filesystem is read-only, so
the template can't live only inside it — see AppRun (4.6) for where it
really ends up. Shipping a pristine copy also means every install starts
from the same known state.

**If skipped:** first run on a clean machine has no INPUT data — missing
config/overview assets, depending on how gracefully the app handles it.

---

### [4.5/4.7] Assemble the AppDir

```text
dist/live-control.AppDir/
├── AppRun                          ← written in 4.6
├── live-control.desktop            ← required at ROOT by appimagetool
├── live-control.png                ← required at ROOT by appimagetool
└── usr/
    ├── bin/
    │   ├── live-control            (the binary; finds ./lib via $ORIGIN)
    │   ├── lib/                    (entire closure)
    │   └── INPUT/                  (template)
    └── share/
        ├── applications/live-control.desktop
        └── icons/live-control.png
```

**Why the odd double location:** `usr/share/…` is the standard place
desktop environments look at when the AppImage is *installed*
(integrated into the app menu); the root-level copies exist because
**appimagetool aborts** if they're missing. The `.desktop` file is what
makes "Micalys Live Control" show up with the right name and icon instead
of a generic executable.

**If skipped:** appimagetool fails with
`Please specify a valid desktop file` — a hard build error, so it can't
be silently wrong.

---

### [4.6] The `AppRun` launcher (runs every time the AppImage starts)

```bash
HERE="$(dirname "$(readlink -f "$0")")"
export LD_LIBRARY_PATH="$HERE/usr/bin/lib:$LD_LIBRARY_PATH"
export GENICAM_GENTL64_PATH="$HERE/usr/bin/lib/gentlproducer/gtl…"
export INPUT_FOLDER="$HOME/.local/share/live-control/INPUT"
mkdir -p "$INPUT_FOLDER"
cp -rn "$HERE/usr/bin/INPUT/." "$INPUT_FOLDER/" 2>/dev/null
exec "$HERE/usr/bin/live-control" "$@"
```

Line by line:

| Line | Why it exists | If missing |
|---|---|---|
| `HERE=…readlink…` | the AppImage is mounted at a random `/tmp/.mount_XXXX`; `readlink -f` finds the real path | launcher breaks under the mount |
| `LD_LIBRARY_PATH` | rpath covers the binary's *direct* deps; `dlopen("libpylon_TL_usb.so")` and similar by-name loads resolve through this path | pylon can't find transport layers → no cameras |
| `GENICAM_GENTL64_PATH` | points GenTL consumers at the bundled `ProducerGEV.cti` / `ProducerU3V.cti` | device discovery finds nothing on machines without pylon |
| `INPUT_FOLDER=…` + `mkdir` + `cp -rn` | the AppImage is **read-only**; writes go to the user's home. `cp -rn` = never overwrite (`n`) existing user data | app either fails to write or, worse, writes into the mount and loses data on unmount |
| `exec …` | replaces the shell process — correct PID, clean signal handling (Ctrl-C, `kill`) reaches the app | signals/wildcard quirks; zombie shell process |

**If AppRun itself is skipped:** the AppImage runtime doesn't know how to
start the app — nothing runs.

---

### [4.8] appimagetool

```bash
"$TOOL" "$APPDIR" "$OUT"
```

**What:** packs the AppDir into a squashfs (zstd-compressed, read-only)
and prepends the mount-and-run runtime — that concatenation *is* the
`.AppImage`. Auto-downloads `appimagetool` from the official GitHub
releases on first use.

**If skipped:** you have an AppDir — fine for `AppRun` testing on this
machine, but nothing you can ship as one file.

---

### Final reminders block

Not build steps — guardrails printed at the end:

- **glibc version** (`ldd --version`): the binary runs on distros with
  this glibc or **newer**, never older. Built on Ubuntu 24.04 (2.39) ⇒
  won't run on 20.04. Rule: build on the oldest supported target.
- **clean-machine test** (EMBED_PLAN 4.9): the only real proof — run the
  AppImage on a VM/PC without any of the dev libraries installed.
- **dialout group**: user needs it for serial access to the microscope stage.
- **libfuse2**: needed to run AppImages on Ubuntu 22.04+.

---

## 4. Quick reference — symptom → likely cause

| Symptom on clean machine | Missing step |
|---|---|
| `error while loading shared libraries: libpylonc.so.10…` | 4.2b (binary deps) — or rpath, if run outside the AppImage |
| `… libopencv_core.so.406: cannot open…` | 4.2b |
| `camera initialization failed: Pylon initialization failed` | 4.2a (pylon runtime) or 4.2d (fixpoint walk) |
| Pylon inits, but **no cameras found** | `GENICAM_GENTL64_PATH` / missing TL or gentlproducer (4.2a, 4.6) |
| Random crashes / NSS errors on other distros | glibc was bundled (4.2b filter removed) |
| App can't save overview/session files | INPUT template / AppRun copy logic (4.3, 4.6) |
| appimagetool aborts early | desktop file / icon not at AppDir root (4.5) |
| Works on dev machine, fails on clean one | 4.2d — dev machine's `/opt/pylon/lib` masked the gap |

## 5. Size budget (why 148 MB)

| Component | Approx. | Note |
|---|---|---|
| Go binary | 48 MB | includes embedded web UI |
| pylon runtime (curated) | ~57 MB | was **1.4 GB** before curation |
| OpenCV closure | ~150 MB | incl. `libicudata` 30 MB, `gdal` 25 MB + geospatial deps |
| FFmpeg + codec zoo | ~70 MB | `libavcodec` links x264/x265/aom/dav1d/… |
| GUI stack (Qt5/Qt6/GL/GTK parts) | remainder | pulled in by OpenCV `highgui` |

> Going below ~150 MB is **not possible at bundle level**: the binary
> references symbols from *every* OpenCV module (gocv links its complete
> shim set), so unused modules cannot be removed with `patchelf`.
> The next real win is a custom slim OpenCV build / trimmed gocv link —
> a build-time project, not a script change.

## 6. Re-verifying after touching the exclusion list

```bash
# 1. confirm nothing kept links/dlopens what you cut
for f in /opt/pylon/lib/*.so*; do ldd "$f" | grep -i <cut-lib-name>; done

# 2. rebuild and start the AppImage headless (camemu camera needs no hardware)
./build-appImage.sh
timeout 25 xvfb-run -a ./dist/Micalys-LiveControl-x86_64.AppImage
# expect in output:  "SQLite connected successfully"
#                   "WebRTC server starting on :8080"
#                   "Active PixelFormat: Mono8"   ← camera path exercised

# 3. the real proof: same test on a clean machine / VM (EMBED_PLAN 4.9)
```
