# CI setup — what was done, and how to keep using it

The log of how the GitHub Actions pipeline (`../.github/workflows/build-deb.yml`)
was brought up on 2026-12-21 for `goku123-web/live-control-ci`, plus the
day-to-day operations from here on. The general flow lives in
BUILD_REPRODUCIBLE.md §12 — this file is the hands-on companion.

## 1. The shape of it

```
ONE human act (browser, once):                     EVERY CI RUN (GitHub ubuntu-latest):
  laptop: build-linux/pylon/                          ├─ download pylon tarball from the
  └─ upload tarball to the private                        private "pylon-linux" release
     release tagged "pylon-linux"                       │  + sha256 check vs pins.env
        (repo is private → asset                         ▼
         is private)                                  ├─ build the pinned image ON the
                                                       │  runner (same Dockerfile + gates,
                                                       │  layers cached via actions/cache)
                                                       ▼
                                                       ├─ build-deb.sh in the container
                                                       │  (Go caches via actions/cache)
                                                       ├─ drift check → Release (.deb)
                                                       └─ Inno twin: see build-windows/
```

- **2026-12-22 redesign**: fully self-contained — no prepared machine,
  no ghcr package, no `push-builder-image.sh` step. The tarball enters
  GitHub exactly once as a private release asset; CI builds the image
  itself every run. The old two-lane flow (ghcr image + package access
  grant) is history — kept in §2 below for the record.
- CI only triggers on **tag push** (`v*` or plain numbers like `1.1.0`) or a
  manual **workflow_dispatch** run — never on a plain `main` push.
- Tag with a plain number: `git tag 1.1.0`. A `v` prefix leaks into the .deb
  version via `git describe`.
- Speed: first run ~10 min (image layers + cold Go); warm ~3–4 min.

## 2. One-time setup, as performed (2026-12-21)

1. Created `goku123-web/live-control-ci` on GitHub — completely empty (no
   README/.gitignore/license; GitHub's checkboxes add a conflicting commit).
2. Created a **classic PAT** (Settings → Developer settings → Personal access
   tokens → Tokens (classic)) with `repo` + `write:packages`.
   ⚠️ Fine-grained PATs do not work with ghcr; classic only.
3. Pushed the builder image:
   ```bash
   docker login ghcr.io -u goku123-web          # password = the PAT
   ./build-linux/push-builder-image.sh ghcr.io/goku123-web
   ```
   → `ghcr.io/goku123-web/live-control-deb-builder:u24.04-go1.26.4-pylon26.08.1`
4. Wired the repo:
   ```bash
   git remote add origin https://github.com/goku123-web/live-control-ci.git
   git push -u origin main
   ```
5. Granted CI pull access: package page → **Package settings** →
   **Manage Actions access** → added `live-control-ci` with **Read**.
   (The package is user-owned and private — without this the workflow's
   GITHUB_TOKEN gets `403` on the pull. Do NOT make the package public:
   it embeds the proprietary pylon SDK.)
6. Pushed tag `1.0.0` → first CI run.

### Bugs hit during bring-up

| Symptom | Cause | Fix |
| --- | --- | --- |
| `permission_denied: The token provided does not match expected scopes` (docker push) | PAT generated with no scopes ticked (only `write:discussion`, wrong group) | regenerate with `write:packages`; verify via `curl -sI -H "Authorization: token <PAT>" https://api.github.com/user \| grep -i x-oauth-scopes` |
| 404 on the package settings URL | browser signed in as a different account — private packages 404 for strangers | sign in as the package owner |
| `403 Forbidden` pulling the image in CI | private package not linked to the repo | step 5 above |
| `error obtaining VCS status: exit status 128` during `go build` | container runs as root over the runner-owned checkout → git "dubious ownership"; Go's VCS stamping aborts (note: `git describe` in build-deb.sh:21 fails *silently* — `2>/dev/null \|\| true` — so only go build exposes it) | `build-deb-docker.sh` now runs `git config --global --add safe.directory /work` before `build-deb.sh` (container is `--rm`, config evaporates) |

## 3. Cutting a release (the routine)

```bash
git push origin main
git tag 1.0.1                    # plain number, NO "v" prefix
git push origin 1.0.1            # fires the workflow
```

Watch: `https://github.com/goku123-web/live-control-ci/actions`.
A green run ends with a Release named after the tag containing
`live-control_<tag>_amd64.deb`, `deb-sha256s.txt`, `bundled-libs.txt`.

Performance: a cold run is ~4:45; warm runs ~2 min. The workflow
restores GOCACHE/GOMODCACHE through `actions/cache` (build-deb-docker.sh
bind-mounts host dirs instead of named volumes when GO_BUILD_CACHE_DIR /
GO_MOD_CACHE_DIR are set), and the .deb is zstd-compressed
(`dpkg-deb -Zzstd`) instead of xz. The first run after a go.sum change
re-populates the cache.

Re-running after a failure: Actions → the failed run → **⋯ → Re-run failed
jobs**. No new tag needed unless the fix requires a code change — then move
the tag:

```bash
git tag -d 1.0.1 && git push origin :refs/tags/1.0.1   # only if no Release
git tag 1.0.1 && git push origin 1.0.1                 # was created yet
```

## 4. Changing ingredients (rare)

Any change to `build-linux/pins.env` (pylon, Go, Ubuntu base) is now a
pure git operation — commit the new pins, push a tag; the next CI run
builds the new image itself. For a **new pylon tarball**, also upload
the new file to the `pylon-linux` release (the sha256 in pins.env is
what CI verifies against). If the bundled library set changed on
purpose, refresh the drift baseline:
`cp dist/bundled-libs.txt build-linux/baseline-libs.txt` (see
BUILD_REPRODUCIBLE.md §7).

_The original section (kept for history): any change to `pins.env`
required the laptop to hold the tarball in `build-linux/pylon/` and a
`push-builder-image.sh` run — that lane is now optional, not required._

## 5. Token hygiene

- PATs are password-equivalent. Never paste one into a file in the repo —
  it happened twice during bring-up (caught and removed both times).
- Scope tokens minimally (`repo` + `write:packages` covers git push, ghcr
  push, and API calls), and revoke any token that has been pasted anywhere.
- The `docker login` and `git push` prompts can share one token; `gh` CLI,
  if used, wants `gh auth login` separately.

## 6. Open items after bring-up

- [x] VCS fix (`safe.directory` in build-deb-docker.sh) shipped and tag
      `1.0.0` re-pointed at it — see §3 for the commands
- [x] First fully green run + Release `1.0.0` verified
      (2026-12-21: run succeeded; release carries live-control_1.0.0_amd64.deb,
      deb-sha256s.txt, bundled-libs.txt)
- [x] `pylon-linux` release created with the pylon tarball uploaded
      (2026-12-23: asset digest verified byte-identical to pins.env)
- [x] First green run of the self-contained workflow (workflow_dispatch)
      (2026-12-23: run 51268354111 — tarball 26s, image build 186s,
      .deb build + drift check 197s, total ~7 min cold)
- [ ] PAT used during bring-up revoked and replaced
