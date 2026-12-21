# `build-deb.sh` — how the .deb package build works

Sibling of [`BUILD_APPIMAGE.md`](BUILD_APPIMAGE.md) (the AppImage flow —
not replaced by this one, both ship together). This doc explains
[`build-deb.sh`](build-deb.sh) with the same style: what each step does,
**why** it exists, and **what breaks** when you skip it.

---

## 1. What the script produces

An installable Debian package:

```
live-control_<version>_amd64.deb   (~130 MB, zstd-compressed)
```

Installing it (`sudo apt install ./live-control_…_amd64.deb`) places:

| Installed path | Content |
|---|---|
| `/opt/live-control/live-control` | the binary |
| `/opt/live-control/lib/` | bundled pylon + OpenCV + FFmpeg libraries |
| `/opt/live-control/INPUT/` | pristine INPUT template |
| `/usr/bin/live-control` | launcher script (the deb's `AppRun` twin) |
| `/usr/share/applications/live-control.desktop` | app-menu entry |
| `/usr/share/icons/hicolor/512x512/apps/live-control.png` | icon |

…and registers everything with `dpkg`/`apt`: visible in `apt list`,
upgradable, cleanly removable (`sudo apt remove live-control`).

### AppImage or .deb — when to use which

| | AppImage (`build-appImage.sh`) | .deb (`build-deb.sh`) |
|---|---|---|
| Install | none — download & double-click | `sudo apt install ./x.deb` |
| Target | any distro, any user, no root | Debian/Ubuntu family, root |
| Dependency safety | printed reminder only | **enforced**: `Depends: libc6 (>= …)` — apt refuses to install on too-old systems instead of letting the app crash |
| Uninstall / upgrade | delete file | `apt remove` / `apt install` new version |
| System integration | per-user desktop entry | system-wide menu entry, icon cache |
| Size | ~148 MB (zstd squashfs) | ~130 MB (zstd) |
| Payload | **identical binary + identical library closure** | same |

Both scripts share steps 4.1 + 4.2 (build + library closure) **by
duplicated code** — keep the two copies in sync. `dist/` is shared:
rebuilding either refreshes `dist/live-control` and `dist/lib`.

---

## 2. Mind map — the complete workflow

```text
build-deb.sh
│
├── [0] SETUP — same REPO detection as build-appImage.sh
│     ├── ARCH      ← dpkg --print-architecture (amd64)
│     ├── VERSION   ← git describe, Debian-legal charset
│     │     └── v1.2-3-gabc-dirty → v1.2+3.gabc.dirty
│     │         └── must start with a digit → else 0.0.0+<hash>
│     └── MAINTAINER ← git config user.name / user.email
│
├── [4.1] BUILD BINARY          ┐
│     └── -r $ORIGIN/lib        │ identical to the AppImage flow
│         + readelf verify      │ (see BUILD_APPIMAGE.md §3 for the
├── [4.2] LIBRARY CLOSURE       │  full what/why/if-skipped of these)
│     ├── (a) curated pylon     │
│     ├── (b) ldd binary deps   │
│     ├── (c) "not found" check │
│     └── (d) fixpoint walk     ┘
│
├── [STAGE] assemble package tree → dist/deb/live-control/
│     ├── opt/live-control/{binary, lib/, INPUT/}
│     ├── usr/bin/live-control        ← launcher (wrapper script)
│     ├── usr/share/{applications,icons}/
│     └── DEBIAN/{control, postinst}
│
├── [CONTROL] metadata
│     ├── Package/Version/Arch/Maintainer/Description
│     └── Depends: libc6 (>= X)
│           └── X = highest GLIBC_x.y referenced by binary OR any
│               bundled lib (objdump scan) — enforced at install time
│
├── [POSTINST] root hook after install
│     ├── update-desktop-database / icon cache  (|| true — optional)
│     └── prints one-time setup notes (dialout, pylon udev)
│
├── [LAUNCHER] /usr/bin/live-control — same env as AppRun:
│     ├── LD_LIBRARY_PATH=/opt/live-control/lib
│     ├── GENICAM_GENTL64_PATH=…/gentlproducer/gtl
│     └── INPUT_FOLDER=$HOME/.local/share/live-control/INPUT
│           └── writable copy seeded from /opt template (cp -rn)
│
├── [MODES] policy-normalize: 644 files / 755 dirs, exec bits only on
│     binary + launcher + postinst   (stops umask leaking into the deb)
│
└── [BUILD] dpkg-deb --root-owner-group -Zzstd → dist/live-control_…deb
```

---

## 3. Step-by-step: what, why, and what happens if you skip it

### [0] Setup — `REPO`, `ARCH`, `VERSION`, `MAINTAINER`

**What:** find the source dir (same detection as the AppImage script —
works from workspace root or inside `live-control/`), then collect the
four package facts. `VERSION` derivation has two Debian rules baked in:

1. **no `-` allowed** in a version → `v1.2-3-gabc-dirty` becomes
   `v1.2+3.gabc.dirty` (first `-` = the Debian `+` separator, rest `.`)
2. **must start with a digit** → a bare commit hash gets a `0.0.0+`
   prefix → `0.0.0+ead3e52.dirty`

Both are enforced because `dpkg-deb` hard-fails on illegal versions —
the first build attempt of this script actually died with
`version number does not start with digit`.

Override for releases: `DEB_VERSION=1.2.0 ./build-deb.sh`.

**If skipped:** `dpkg-deb: error: … version number does not start with
digit` (or an unparseable version) at the very last step.

---

### [4.1] + [4.2] Binary build and library closure — *identical to the AppImage flow*

Byte-for-byte the same blocks as `build-appImage.sh`:

- **4.1** — `go build -ldflags '-r $ORIGIN/lib'` + `readelf` check
  → the binary finds `lib/` **next to itself**; in the deb that is
  `/opt/live-control/lib`, so the exact same binary works in both
  containers.
- **4.2a** — curated pylon runtime (~55 MB, transport layers + GenTL
  producers, *not* the full 1.4 GB `/opt/pylon/lib`)
- **4.2b** — non-glibc deps of the binary (OpenCV, FFmpeg, GL…)
- **4.2c** — the "not found" abort check
- **4.2d** — the fixpoint walk that closes the bundle (deps of pylon's
  dlopen'd modules)

The full what/why/if-skipped reasoning for each lives in
[BUILD_APPIMAGE.md §3](BUILD_APPIMAGE.md) and applies here unchanged —
**the container differs, the payload must not.** Skipping any of these
breaks the deb in exactly the ways described there
(`error while loading shared libraries…`, `Pylon initialization failed`,
works-on-dev-machine-dies-on-clean-machine, …).

---

### [STAGE] Assemble the package tree

```text
dist/deb/live-control/
├── DEBIAN/          ← package metadata (never installed to disk)
└── opt/ + usr/      ← payload, extracted to / at install
```

**Why `/opt/live-control`** and not `/usr/lib` or `/usr/share`: FHS
reserves `/opt` for self-contained add-on software. The app ships
**private copies** of pylon/OpenCV/FFmpeg libraries; putting them in the
system library path would shadow or clash with distro packages of the
same libs. Nothing in `/opt` is on the default loader path — which is
fine, because the launcher (below) sets `LD_LIBRARY_PATH` explicitly.

**If skipped / moved elsewhere:** the libraries would need to be
registered with `ldconfig` (a `postinst` running `ldconfig` + a conf
file), polluting the system library search for every other program.

---

### [CONTROL] `DEBIAN/control` — package metadata

```
Package: live-control
Version: 0.0.0+ead3e52.dirty
Architecture: amd64
Maintainer: GokulMedprime <gokul@medprimetech.com>
Depends: libc6 (>= 2.38)
Description: …
```

**Why `Depends: libc6 (>= X)` is computed, not hardcoded:**

```bash
GLIBC_MIN="$({ objdump -T dist/live-control; objdump -T dist/lib/*.so*; } \
	| grep -o 'GLIBC_[0-9][0-9.]*' | sort -uV | tail -1 …)"
```

It scans the dynamic symbol table of the binary **and every bundled
library** for `GLIBC_x.y` version references and takes the maximum — the
oldest glibc that can satisfy the whole payload. This is the deb flow's
answer to the AppImage's printed reminder ("binary refuses to run on
older Linuxes"): here it is **enforced** — `apt` refuses to install on a
system whose libc6 is older, with a clear message, instead of the app
crashing at startup with a cryptic `version GLIBC_2.38 not found`.

**If skipped:** install succeeds on any system; on too-old ones the app
dies at first run with `symbol lookup error… GLIBC_2.xx not found`.

---

### [POSTINST] `DEBIAN/postinst` — root hook

Runs once as root after the files land. Deliberately harmless:

```bash
set -e
update-desktop-database … || true      # refresh app-menu cache
gtk-update-icon-cache … || true        # refresh icon cache
cat <<'NOTE' … NOTE                    # one-time setup notes
```

**Why every action is `|| true`:** the package must install cleanly on
minimal servers that lack desktop tooling. A failing optional hook must
never abort an install halfway.

**The printed notes** cover what a package *cannot* do for the user:

- **dialout group** — stage access is serial; only the admin can decide
  which users get it: `sudo usermod -aG dialout "$USER"` + re-login.
- **Basler pylon udev rule** — the deb bundles pylon *libraries*, but
  USB camera device permissions come from udev rules that ship with
  Basler's own installer. (Same caveat as the AppImage flow.)

**If skipped:** installs still work; the app-menu entry may not appear
until the desktop session refreshes its caches, and users don't learn
about the dialout/udev setup until something doesn't work.

---

### [LAUNCHER] `/usr/bin/live-control` — the deb's `AppRun`

```bash
DIR=/opt/live-control
export LD_LIBRARY_PATH="$DIR/lib:$LD_LIBRARY_PATH"
export GENICAM_GENTL64_PATH="$DIR/lib/gentlproducer/gtl…"
export INPUT_FOLDER="${INPUT_FOLDER:-$HOME/.local/share/live-control/INPUT}"
mkdir -p "$INPUT_FOLDER"
cp -rn "$DIR/INPUT/." "$INPUT_FOLDER/" 2>/dev/null
exec "$DIR/live-control" "$@"
```

Line by line — same roles as the AppImage `AppRun`
(details in [BUILD_APPIMAGE.md §3/4.6](BUILD_APPIMAGE.md)):

| Line | Why |
|---|---|
| `LD_LIBRARY_PATH` | binary's rpath covers direct deps; pylon's by-name `dlopen`s (transport layers, log4cpp) resolve through this |
| `GENICAM_GENTL64_PATH` | GenTL producers for camera discovery |
| `INPUT_FOLDER` + `cp -rn` | `/opt` is root-owned and read-only for users; the app writes into INPUT, so it gets a writable per-user copy in `$HOME`, seeded from the pristine template. `-n` = never clobber existing user data on later runs |
| `exec` | replace the shell — correct PID, clean signal handling |

**If skipped** (users run `/opt/live-control/live-control` directly):
no cameras found (dlopen/GenTL paths missing), and writes into INPUT
fail on multi-user machines.

---

### [MODES] Permission normalization

```bash
find "$STAGE" -type d -exec chmod 755 {} +
find "$STAGE" -type f -exec chmod 644 {} +
chmod 755 …/DEBIAN/postinst …/usr/bin/live-control …/opt/live-control/live-control
```

**Why:** `dpkg-deb` records whatever modes the staged files have. The
build machine's umask (e.g. `002` → 664/775) would leak into the
package — group-writable system files are a lint error and a (minor)
security smell. Normalize to Debian policy, then re-add exec bits on
exactly the three files that need them.

**If skipped:** package still works; `lintian` flags it and downstream
repos (or paranoid sysadmins) reject it.

---

### [BUILD] `dpkg-deb --root-owner-group -Zzstd --build`

| Flag | Why |
|---|---|
| `--root-owner-group` | records `root:root` ownership **without needing sudo or fakeroot** — a normal user can build the package |
| `-Zzstd` | zstd compression — several times faster to build and unpack than the old xz at ~8% size cost; dpkg ≥ 1.21 (Ubuntu 22.04+) builds and consumes it |
| `--build` | packs `DEBIAN/` as the control archive + the rest as data, into one `.deb` (an `ar` archive — inspect with `ar t`) |

**If skipped:** you have a staged tree, nothing installable.

---

## 4. Quick reference — symptom → likely cause

| Symptom | Cause |
|---|---|
| `dpkg-deb: version number does not start with digit` | version sanitization removed / tag missing — see [0] |
| apt refuses: `depends: libc6 (>= x) …` | **that is the mechanism working** — target OS is older than the build glibc. Build on the oldest supported distro. |
| Install OK, launch fails `error while loading shared libraries…` | closure step skipped (4.2b/4.2d) — see BUILD_APPIMAGE.md §4 |
| Launch OK, `camera initialization failed` | pylon curation (4.2a) or `LD_LIBRARY_PATH` in launcher |
| Pylon OK, but no cameras found | `GENICAM_GENTL64_PATH` missing in launcher / gentlproducer not staged |
| Stage controls fail (serial permission denied) | user not in `dialout` — see postinst note |
| USB camera not detected | pylon udev rules missing — install Basler pylon once |
| App-menu entry missing | desktop file/icon not staged, or caches stale (postinst) |
| User data lost between versions | `cp -rn` changed to plain `cp` (template would overwrite user INPUT) |

## 5. Verify a built package (no install needed)

```bash
dpkg-deb -I  dist/live-control_*_amd64.deb     # metadata incl. Depends
dpkg-deb -c  dist/live-control_*_amd64.deb     # file list + modes

# payload smoke test without installing: extract, run with the
# launcher's environment (camemu camera → no hardware needed)
rm -rf /tmp/deb-x && mkdir /tmp/deb-x
dpkg-deb -x dist/live-control_*_amd64.deb /tmp/deb-x
cp -r /tmp/deb-x/opt/live-control/INPUT /tmp/deb-input
D=/tmp/deb-x/opt/live-control
timeout 25 xvfb-run -a env \
	LD_LIBRARY_PATH="$D/lib" \
	GENICAM_GENTL64_PATH="$D/lib/gentlproducer/gtl" \
	INPUT_FOLDER=/tmp/deb-input \
	"$D/live-control"
# expect: "SQLite connected successfully"
#         "WebRTC server starting on :8080"
#         "Active PixelFormat: Mono8"     ← camera path exercised

# the real proof: install on a clean Debian/Ubuntu VM, run
# `live-control`, then `sudo apt remove live-control` and confirm
# /opt/live-control and /usr/bin/live-control are gone.
```
