# `build-linux/build-deb-docker.sh` — reproducible .deb builds

Companion of [`BUILD_DEB.md`](../BUILD_DEB.md) (which explains the package
*contents*). Everything for the reproducible build lives in this folder,
`build-linux/`. This doc explains how the build is made **reproducible**: same
.deb every time, regardless of which machine builds it — and what to do
when Ubuntu releases change.

---

## 1. The problem

`build-deb.sh` is deterministic, but it is deterministic *about its
inputs* — and four of its inputs come from the build machine:

| Input | Where it comes from | What changes it |
|---|---|---|
| pylon runtime (`/opt/pylon/lib`) | whatever pylon is installed | reinstalling/ upgrading pylon |
| OpenCV + FFmpeg libs | `apt` on the build machine | Ubuntu release or `apt upgrade` |
| Go toolchain | `go` on `$PATH` | Go upgrade |
| glibc the bundle is built against | the machine's libc | Ubuntu release |
| `Maintainer:` in DEBIAN/control | builder's git config | building on another machine |

Bundled-library versions silently drift when any of those move. The
.deb keeps working on the *build* machine — and breaks or behaves
differently elsewhere.

## 2. The fix: pin the container, not the machine

All variability is moved into one Docker image whose every ingredient is
checksum-pinned in [`pins.env`](pins.env). The flow:

```
build-linux/pins.env ──────────────┐
build-linux/Dockerfile ────────────┼──> docker build ──> live-control-deb-builder:…
build-linux/pylon/*.tar.gz ────────┘    (every ingredient      │  ubuntu 24.04 @ digest
                                  checksum-verified)     │  + go 1.26.4 @ sha256
                                                          │  + pylon 26.08.1 @ sha256
                                                          │  + apt universe of 24.04
                                                          v
source tree ──bind-mount──> docker run ──> ../build-deb.sh ──> dist/live-control_….deb
(named volumes keep           (unchanged!)     │                     │
 go caches between runs)                      v                     v
                                  build-linux/baseline-libs.txt    dist/deb-sha256s.txt
                                  (drift alarm)              (build log)
```

`build-deb.sh` itself is **not modified** — it simply runs inside the
pinned image, so its `ldd` walk copies exactly the library versions the
pins define.

## 3. Current baseline (the manifest)

Recorded 2026-12-18, from the known-good Ubuntu 24.04 build:

| Component | Version | Pinned by |
|---|---|---|
| Ubuntu base | 24.04, digest `b70dd3c4…20e18` | `UBUNTU_IMAGE` |
| glibc (build-side) | 2.39 | frozen by base digest |
| OpenCV | 4.6.0 | frozen by base digest (apt) |
| FFmpeg libs | 24.04's series | frozen by base digest (apt) |
| Go | 1.26.4, sha256 `1153d3d5…3ad7f` | `GO_VERSION` + `GO_SHA256` |
| Basler pylon | 26.08.1, sha256 `5b250334…bea4d` | `PYLON_*` |
| Maintainer | GokulMedprime <gokul@medprimetech.com> | `DEB_MAINTAINER` |
| Go module versions | per `go.sum` | committed with the source |

## 4. Files (all in `build-linux/`) — what each does and why it's needed

One rule governs everything: **versions may only be written in
`pins.env`** — never in the scripts.

| File | What it does | Why it's needed |
|---|---|---|
| [`pins.env`](pins.env) | holds every version in one place: Ubuntu image digest, Go version + sha256, pylon version + sha256, maintainer name | the single source of truth — to change what goes into the .deb you edit this one file. The base is pinned by digest, not by the `24.04` label: the label silently receives updates over time, the digest freezes apt's package universe forever |
| [`Dockerfile`](Dockerfile) | builds the image: pinned Ubuntu + apt packages (OpenCV, FFmpeg, build tools, Wayland headers) + pylon from the local tarball + Go from the official tarball | makes the build independent of the host machine. Every ingredient is checksum-verified during the image build — a wrong or re-downloaded "current" file fails the build instead of quietly changing the .deb |
| [`build-deb-docker.sh`](build-deb-docker.sh) | the one command, four stages: verify pins → build image (cached no-op unless pins changed) → run `build-deb.sh` **unchanged** inside → drift-check + sha256 log | one command, same result, for anyone on any machine. The drift check is the alarm that was missing — previously version changes were invisible |
| [`pylon/`](pylon/README.md) | holds the exact Basler installer tarball + upgrade README | `/opt/pylon` on a random machine could be anything. Basler does not archive old versions — keeping this copy protects availability |
| `baseline-libs.txt` | the recorded 291-library list from the first known-good container build | the golden sample every build is compared against. **Commit it, never delete it**; refresh it only after an intentional pin change (§7) |
| `../dist/deb-sha256s.txt` | append-only log, one checksum + timestamp per build | answers "which exact package did we ship in March?" with proof |

`build-deb.sh` itself is deliberately untouched — the same script, just
executed inside the right environment, so its `ldd` walk now copies
exactly the versions the pins define.

## 5. Using it

One-time setup (already done): the pylon tarball matching `pins.env`
sits in `build-linux/pylon/`.

Everyday build — from the repo root:

```bash
./build-linux/build-deb-docker.sh
```

That runs the four stages: verify pins → build image (cached no-op
unless pins changed) → build the .deb inside it → drift-check + log the
sha256. The host needs nothing but Docker.

## 6. How drift is caught

After every build the wrapper lists `dist/lib` (sonames = versions) and
diffs it against `build-linux/baseline-libs.txt`:

- **match** → the bundled library set is byte-for-byte the recorded one;
- **mismatch** → the build *fails* with a diff. Either it's drift
  (something changed although pins didn't — investigate), or it's
  intentional (you changed a pin — review, retest, then refresh the
  baseline with the `cp` command the failure message prints).

The first successful run creates the baseline. Commit it with the
source and never delete it.

## 7. Changing a pin (e.g. pylon upgrade)

1. Get the new artifact (e.g. new pylon tarball → `build-linux/pylon/`).
2. Edit `build-linux/pins.env` — version, filename, sha256.
3. `./build-linux/build-deb-docker.sh` → image rebuilds, .deb builds, drift alarm fires.
4. Test-install on a clean machine.
5. Refresh `build-linux/baseline-libs.txt` (command from the failure message).
6. Commit pins.env + baseline together — one reviewable "version bump".

## 8. When Ubuntu changes

Two directions, two answers:

**The build machine's Ubuntu changes** — irrelevant. The build never
touches the host again; it only needs Docker.

**A new Ubuntu release must be *supported*** — keep building on the
**oldest** Ubuntu still supported (today: 24.04). glibc is
forward-compatible and the deb's computed `Depends: libc6 (>= GLIBC_MIN)`
already refuses installation on anything older, so a 24.04-built .deb
installs and runs on 24.04, 25.04, 26.04, … . When 24.04 support is
eventually dropped, that's a deliberate re-baseline: pin a new
`UBUNTU_IMAGE` digest, update the manifest table above, rebuild,
retest on the new oldest target, refresh the baseline — and ship it as a
version bump, never as silent drift.

## 9. Known gaps / next steps

- ~~No git repository yet~~ — done (2026-12-21): repo initialized, tag
  `1.0.0` set. Tag with plain numbers (`git tag 1.2.0`) — `git describe`
  feeds `build-deb.sh`'s version, a "v" prefix would leak into it.
- ~~CI~~ — done, see §12.
- **Tarball storage** — `build-linux/pylon/` (981 MB) is git-ignored. Keep a
  copy on an internal share; pins.env's sha256 makes any copy
  verifiable.

## 10. Bring-up log (2026-12-18) — how this flow was set up

Kept as a record of what was done and what the first runs caught.

**Steps taken:**

1. Recorded the known-good baseline: Ubuntu 24.04 (by digest), Go
   1.26.4, pylon 26.08.1, OpenCV 4.6.0, glibc 2.39, maintainer.
2. Collected the exact pylon installer actually used (981 MB, from
   `~/Downloads`) into `build-linux/pylon/`, with its sha256.
3. Wrote the Dockerfile and the wrapper script — `build-deb.sh` left
   untouched.
4. First end-to-end run: three failures, each a hidden host dependency
   the container made visible (table below).
5. Verified reproducibility with a second run: identical 291-library
   set, drift check passed, ~77 s wall time from cached image.

**Failures caught on first run, and their fixes:**

| # | Failure | Fix | Lesson |
|---|---|---|---|
| 1 | pylon tarball extracts its .debs at the top level (no subdirectory), so the install path matched nothing | locate the deb by name with `find`; also deliberately skip the `codemeter` licensing deb in the same tarball | the tarball layout is now documented, not assumed |
| 2 | `curl: certificate error` downloading the Go tarball | add `ca-certificates` to the image | the box must be self-sufficient |
| 3 | Go compile died on missing Wayland headers | add `libwayland-dev` + `libxkbcommon-dev` | the host had these installed for forgotten reasons — a hidden dependency nobody would have remembered on a new machine. The container turned it into a written-down fact |

**The one-sentence summary:**

> The build now happens inside a sealed, fingerprint-checked image with
> a golden-sample comparison — so every .deb is provably made of the
> same ingredients no matter who builds it, where, or when, and host
> Ubuntu upgrades no longer affect the product.

## 11. `build-deb-docker.sh`, step by step

What each part of the wrapper does, why it's there, and what happens
when it fails. Line numbers refer to the script as of 2026-12-18.

### Setup (before any real work)

- **`set -euo pipefail`** (`:9`) — the safety switch: stop on the first
  error, treat unset variables as errors, fail if any part of a pipe
  fails. Without it a broken step mid-script would continue and produce
  a "successfully" built bad package.
- **Find the repo root** (`:13-16`) — one level up from the script
  (it lives in `build-linux/`), with the same workspace-root fallback as
  `build-deb.sh`. Everything later refers to `$REPO`, so the script
  works from any directory.
- **Load the pins** (`:19-20`) — sources `pins.env`; all versions and
  checksums come from that one file, which is why versions appear
  nowhere else in the script. `DEB_MAINTAINER` is exported so it
  reaches inside the container later.
- **Derived paths** (`:22-24`) — pylon folder, baseline file, and the
  image name, which is *built from the pins*
  (`…go1.26.4-pylon26.08.1`): different pins can never be confused with
  an old image.

### Stage 1 — verify the pylon tarball (`:29-40`)

Checks the tarball exists in `build-linux/pylon/` and its sha256 matches
`pins.env` exactly — *before Docker even starts*, so a wrong tarball
gives a clear two-line error instead of a confusing failure deep inside
the image build. On failure: nothing is built.

### Stage 2 — build the pinned image (`:42-56`)

`docker build` from `Dockerfile` with every pin passed as a build-arg.
Two deliberate details:

- the build context is only `build-linux/pylon/`, not the repo — the
  multi-GB `dist/` never travels to the Docker daemon;
- Docker caches every layer, so when neither pins.env nor the
  Dockerfile changed this stage is a sub-second no-op (why a warm
  rebuild takes ~77 s end to end).

On failure: an ingredient failed its checksum or a package wouldn't
install; the error names the exact layer.

### Stage 3 — build the .deb inside the image (`:59-75`)

One `docker run` that:

- **bind-mounts the source tree** at `/work` — the container builds
  your actual code; the code is never baked into the image, so source
  changes need no image rebuild;
- **mounts two named volumes** as the Go caches (compiled packages +
  downloaded modules) — they survive between runs, so builds don't
  re-download and recompile the world;
- **passes `DEB_MAINTAINER`** inside, so the control file's maintainer
  comes from the pins, not the builder's personal git config;
- runs `bash build-deb.sh && chown -R <you> dist` — your original
  script **unchanged**, then hands `dist/` back to your user (the
  container runs as root; without the chown, `dist/` would fill with
  root-owned files).

On failure: the actual build broke (compile error, missing library) —
you see `build-deb.sh`'s own FAIL message.

### Stage 4 — drift check (`:77-102`)

Lists every library in `dist/lib` (sonames encode versions:
`libavcodec60` ≠ `libavcodec61`), sorts, and compares against
`baseline-libs.txt`:

- no baseline yet (first run) → the list is *saved as* the baseline —
  this is how the golden sample was created;
- baseline exists → `diff`: identical prints `no drift: 291 libs
  match`; different **fails the build** with the diff plus guidance —
  if you changed a pin on purpose, the one-line command to accept the
  new baseline is printed; if not, something drifted and must be
  investigated before shipping.

This is the most important stage: every other guarantee is about
*inputs*; this one checks the *output*. It's what makes silent version
changes impossible.

### Tail — record and report (`:105-115`)

Finds the newest .deb, appends its sha256 + filename + timestamp to
`dist/deb-sha256s.txt` (the shipping logbook — any package ever sent
can be identified later), and prints the final summary.

### The guardrails in one line each

| Stage | Guardrail |
|---|---|
| setup | right inputs, fail-fast |
| 1 — verify tarball | pylon is the exact recorded version |
| 2 — build image | environment is the exact recorded one |
| 3 — build inside | host machine cannot influence the result |
| 4 — drift check | output provably matches the golden sample |
| tail | every build is logged and identifiable |

## 12. CI — GitHub Actions

[`../.github/workflows/build-deb.yml`](../.github/workflows/build-deb.yml).
**Fully self-contained** (since 2026-12-22): every run does everything,
on GitHub's side. No prepared machine, no pre-pushed image, no ghcr
package access to manage.

The one thing CI cannot fetch itself is the 981 MB pylon tarball
(account-gated at Basler, git rejects > 100 MB anyway): it enters
GitHub **exactly once**, as an asset on the private
**`ingredients`** release (browser upload — right-click the tarball
on the laptop → GitHub → Releases → tag `pylon-windows` → attach →
Publish).

Every run then:

1. downloads the tarball from that release and checks its sha256
   against `pins.env`;
2. builds the pinned image right on the runner — same Dockerfile,
   same checksum gates, layers cached across runs via the GitHub
   Actions cache (`type=gha`);
3. runs `./build-linux/build-deb-docker.sh` in **registry mode**
   (the wrapper sees the locally built image, so it skips its own
   tarball-check and image-build stages — both already verified),
   with the Go caches bind-mounted from `actions/cache`;
4. the drift check (§6) runs as always — the baseline travels with
   the source, so a CI build cannot ship anything a local build
   wouldn't — and the .deb + `debled checksums` +
   `bundled-libs.txt` land on a GitHub Release.

**Changing pins:** edit `pins.env`, commit, push a tag. The next run
builds the new image itself — nothing to push from a laptop anymore.
(`push-builder-image.sh` remains for anyone who wants the optional
ghcr lane: a locally built image CI could pull instead — see git
history / CI_SETUP.md for the old two-lane flow.)

**Speed:** first run ~10 min (image layers + cold Go build); warm
runs ~3–4 min (cached layers + Go caches).
