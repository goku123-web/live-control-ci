# Windows CI setup — runbook

Twin of `build-linux/CI_SETUP.md` for the Windows pipeline
(`../.github/workflows/build-windows.yml`). Design: **everything runs
in CI, start to end** — no prepared build machine, no Docker, no oras,
nothing installed on any Windows PC. The shippable artifact is the Inno
Setup **`Micalys-LiveControl-Setup-<version>.exe`** installer; the
portable zip is built alongside it as a no-admin fallback.

## 1. The shape of it

```
ONE human act (browser, once):                     EVERY CI RUN (GitHub windows-2022):
  upload the official pylon                          ├─ MSYS2 ucrt64 + cmake/ninja   (setup-msys2)
  installer .exe to the private                      ├─ Go 1.26.4                    (sha-pinned zip)
  "pylon-windows" release. Done.                     ├─ pylon installer              (downloaded,
        │                                            │   sha-verified, then UNPACKED
        ▼                                            │   WITHOUT running it: Burn /extract +
  the private pylon-windows release                  │   msiexec /a → C:\pylonSDK +
  (repo is private → assets                          │   compat libs; cached per sha)
   are private)                                      ├─ OpenCV 4.6.0                 (built from sha-pinned
                                                    │   sources; 30-60 min once,
                                                    │   then actions/cache)
                                                    ├─ go build + DLL bundling      (build-windows.ps1)
                                                    ├─ DLL drift check              (vs baseline-dlls.txt)
                                                    ├─ Inno Setup (pinned)          → Setup .exe
                                                    └─ .exe + portable zip          → same Release as the .deb
```

- The proprietary pylon SDK enters GitHub exactly once, as the official
  installer on a **private release asset** — the smallest possible
  manual act. CI never *runs* the installer: the Burn engine's /extract unpacks it, and
  `msiexec /a` (administrative install) extracts every file to disk
  without installing drivers or services.
- The first CI run **records** the installer's sha256 into
  `pins-win.env` (key `PYLONINSTALLER_SHA256`) and commits it back;
  every later run verifies it. The unpacked SDK is cached under the
  same sha, so the unpack happens once per installer version.
- Everything else (Go, Inno, OpenCV sources) is sha-pinned from public
  sources — fully automated.

## 2. One-time setup

1. Upload `Basler.pylon.<version>.exe` to a release tagged
   **`pylon-windows`** (browser: Releases → Draft → tag `pylon-windows`
   → drag the installer → Publish). Done 2026-12-23 with
   `Basler.pylon.26.08.1.exe`.
2. Actions → **build-windows** → *Run workflow* on `main`
   (workflow_dispatch). This first run: records + commits the installer
   sha, unpacks the SDK, builds OpenCV (30–60 min, one time), produces
   the exe + zip as workflow artifacts, and creates `baseline-dlls.txt`.
3. Review and commit `baseline-dlls.txt` (its content ships as the
   `dll-list.txt` artifact) — until committed, each run re-creates
   rather than verifies.

That's the entire bring-up — a new contributor with zero Windows
machines could reproduce it.

## 3. Cutting a release

Same tag drives both OSes:

```bash
git push origin main
git tag 1.1.2                # plain number, no "v"
git push origin 1.1.2        # fires build-deb.yml AND build-windows.yml
```

The Release ends up with `live-control_1.1.2_amd64.deb`, the Windows
installer **`Micalys-LiveControl-Setup-1.1.2.exe`**, and the portable
`Micalys-LiveControl-win64-1.1.2.zip` (+ checksum / DLL lists).

The installer (`live-control.iss`) wraps the UNCHANGED portable folder:
same launcher .bat, same %APPDATA% data model — it only adds the
wizard, start-menu/desktop icons, the optional Basler USB driver step,
and uninstall support. The AppId GUID in the .iss is the upgrade
identity: never change it. Building it locally works with any Inno 6+:
`ISCC.exe /DAppVersion=1.1.2 build-windows\live-control.iss`.

## 4. Checks and speed

- **Ingredient verification** — every run re-checks the installer
  against the sha recorded in `pins-win.env`; a swapped installer fails
  before any build time is spent.
- **DLL drift check** — `check-dlls.ps1` against `baseline-dlls.txt`.
- **Caches** — Go module/build caches, the unpacked pylon SDK, and the
  built OpenCV install tree are all cached (`actions/cache`). OpenCV
  rebuilds only on cache miss (first run, ~7 idle days eviction, or a
  bump of `OPENCV_CACHE_KEY`).
- Expect **~8–12 min** per warm run. The first run adds ~40 min for the
  one-time OpenCV compile (plus the installer unpack).

## 5. Gotchas

| Gotcha | Rule |
| --- | --- |
| Replacing the installer | clear `PYLONINSTALLER_SHA256` in `pins-win.env`, re-run workflow_dispatch on main once to re-record (and let it re-commit) |
| If Burn /extract or msiexec cannot unpack a future installer format | fallback: install pylon on any Windows machine, zip `C:\pylonSDK`, upload `pylonSDK.zip`, extend the unpack step to prefer it |
| `windows-latest` | don't — the runner's preinstalled software is part of the environment; stay pinned |
| Cache eviction | an idle week may drop the OpenCV/SDK caches → one slow run rebuilds them automatically |
| MSYS2 package drift | shows up in the DLL baseline check, never silently |
| robocopy exit codes | 0–7 are success — handled by the scripts; don't "fix" |

## 6. Open items after bring-up

- [x] `pylon-windows` release created with the pylon installer
      (`Basler.pylon.26.08.1.exe`, 2026-12-23)
- [ ] First workflow_dispatch run green (records the installer sha,
      unpacks the SDK, builds OpenCV, produces exe + zip artifacts)
- [ ] `baseline-dlls.txt` committed after that run
- [ ] Setup .exe smoke-tested on a clean Windows machine (install →
      run → uninstall leaves nothing behind)
- [ ] First dual-OS tag release verified
