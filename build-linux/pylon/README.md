# build-linux/pylon — the pinned Basler installer

The exact pylon tarball recorded in [`build-linux/pins.env`](../pins.env)
lives here. `build-linux/build-deb-docker.sh` verifies its sha256 before the
Docker image is allowed to build, so this folder + pins.env together
define "which pylon goes into the .deb".

Current pin: `pylon-26.08.1_linux-x86_64_debs.tar.gz`
(from <https://www.baslerweb.com> — keep a copy of the download, Basler
does not archive old versions forever).

If you ever upgrade pylon: download the new tarball, drop it here,
update `PYLON_*` in pins.env (version, filename, sha256), rerun
`./build-linux/build-deb-docker.sh` and refresh `build-linux/baseline-libs.txt`
after retesting. Full procedure in
[`BUILD_REPRODUCIBLE.md`](../BUILD_REPRODUCIBLE.md).
