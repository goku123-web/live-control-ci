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
  zip C:\pylonSDK (right-click ->                     ├─ MSYS2 ucrt64 + cmake/ninja   (setup-msys2)
  compress) -> GitHub Releases ->                     ├─ Go 1.26.4                    (sha-pinned zip)
  tag "ingredients" -> upload                        ├─ pylonSDK.zip                 (downloaded from the
  pylonSDK.zip -> Publish. Done.                     │                                "pylon-windows" release,
        │                                            │                                sha-verified, extracted
        ▼                                            │                                to C:\pylonSDK + compat libs)
  the private "pylon-windows" release                  ├─ OpenCV 4.6.0                 (built from sha-pinned
  (repo is private -> assets                         │                                sources; 30-60 min once,
   are private)                                      │                                then actions/cache)
                                                    ├─ go build + DLL bundling      (build-windows.ps1, unchanged)
                                                    ├─ DLL drift check              (vs baseline-dlls.txt)
                                                    ├─ Inno Setup (pinned)          -> Setup .exe
                                                    └─ .exe + portable zip          -> same Release as the .deb
```

- The proprietary pylon SDK enters GitHub exactly once, through a
  **private release asset** — the smallest possible manual act, done
  in the browser from wherever the SDK already exists.
- The first CI run **records** `PYLONZIP_SHA256` into `pins-win.env`
  and commits it back automatically; every later run verifies it.
- Everything else (Go, Inno, OpenCV sources) is sha-pinned from
  public sources — fully automated.

## 2. One-time setup

1. On whatever machine already has the pylon SDK (your Windows box/VM):
   right-click `C:\pylonSDK` → *Send to → Compressed (zipped) folder*.
   The zip must contain the **pylonSDK folder itself**.
2. GitHub → the repo → *Releases* → **Draft a new release** →
   *Choose a tag* → type **`ingredients`** → *Create new tag* →
   attach `pylonSDK.zip` → **Publish**. (The repo is private, so the
   asset is private; GITHUB_TOKEN can download it in CI.)
3. Actions → **build-windows** → *Run workflow* on `main`
   (workflow_dispatch). This first run: records + commits the pylon
   sha, builds OpenCV (30–60 min, one time), produces the exe + zip
   as workflow artifacts, and creates `baseline-dlls.txt`.
4. Review `baseline-dlls.txt` (it will have been left in the workflow
   workspace — its content is in the `dll-list.txt` artifact) and
   commit it: `Copy-Item dist\dll-list.txt build-windows\baseline-dlls.txt`
   from a local build, or copy the artifact's file. Until committed,
   each run re-creates rather than verifies.

That's the entire bring-up. No machine setup survives this list — a
new contributor with zero Windows machines could reproduce it.

## 3. Cutting a release

Same tag drives both OSes:

```bash
git push origin main
git tag 1.1.0                # plain number, no "v"
git push origin 1.1.0        # fires build-deb.yml AND build-windows.yml
```

The Release ends up with `live-control_1.1.0_amd64.deb`, the Windows
installer **`Micalys-LiveControl-Setup-1.1.0.exe`**, and the portable
`Micalys-LiveControl-win64-1.1.0.zip` (+ checksum / DLL lists).

The installer (`live-control.iss`) wraps the UNCHANGED portable folder:
same launcher .bat, same %APPDATA% data model — it only adds the
wizard, start-menu/desktop icons, the optional Basler USB driver step,
and uninstall support. The AppId GUID in the .iss is the upgrade
identity: never change it. Building it locally works with any Inno 6+:
`ISCC.exe /DAppVersion=1.1.0 build-windows\live-control.iss`.

## 4. Checks and speed

- **Ingredient verification** — every run re-checks pylonSDK.zip
  against the sha recorded in `pins-win.env`; a swapped SDK fails
  before any build time is spent.
- **DLL drift check** — `check-dlls.ps1` against `baseline-dlls.txt`.
- **Caches** — Go module/build caches AND the built OpenCV install
  tree are cached (`actions/cache`). OpenCV rebuilds only on cache
  miss (first run, cache eviction after ~7 idle days, or a bump of
  `OPENCV_CACHE_KEY` in pins-win.env).
- Expect **~8–12 min** per warm run (MSYS2 + Go + pylon + OpenCV
  restore + build + Inno's lzma2/max). The first run adds ~40 min for
  the one-time OpenCV compile.

## 5. Gotchas

| Gotcha | Rule |
| --- | --- |
| pylonSDK.zip layout | zip OF the `pylonSDK` folder (not of its contents); the workflow tolerates both but the folder form is canonical |
| Replacing the SDK | clear `PYLONZIP_SHA256` in `pins-win.env`, re-run workflow_dispatch on main once to re-record |
| `windows-latest` | don't — the runner's preinstalled software is part of the environment; stay pinned |
| Cache eviction | an idle week may drop the OpenCV cache → one slow run rebuilds it automatically |
| MSYS2 package drift | shows up in the DLL baseline check, never silently |
| robocopy exit codes / PS 5.1 | n/a now — the flow is CI-only; scripts still avoid pwsh-only syntax for local runs |

## 6. Open items after bring-up

- [ ] `pylon-windows` release created with `pylonSDK.zip` (private repo)
- [ ] First workflow_dispatch run green (records sha, builds OpenCV,
      produces exe + zip artifacts)
- [ ] `baseline-dlls.txt` committed
- [ ] Setup .exe smoke-tested on a clean Windows machine (install →
      run → uninstall leaves nothing behind)
- [ ] First dual-OS tag release (`1.1.0`) verified
