# Windows build errors and fixes

This document records the Windows CI/build issues encountered while bringing up
`.github/workflows/build-windows.yml` (runner: `windows-2022`) and how each was
resolved. It is a companion to [`CI_SETUP.md`](CI_SETUP.md).

## Scope

The Windows pipeline is fully self-contained:

- runner-preinstalled: Go, Inno Setup 6, 7-Zip
- `msys2/setup-msys2`: ucrt64 GCC/CMake/Ninja + tools
- pylon SDK: downloaded from the private `pylon-windows` release asset
- OpenCV: built from pinned source in CI (cached)
- build: `build-windows.ps1` -> Inno Setup `.exe` -> DLL drift check

Relevant files:

- `.github/workflows/build-windows.yml` — CI workflow
- `build-windows.ps1` — local/CI Windows build script
- `build-windows/live-control.iss` — Inno Setup installer script
- `build-windows/pins-win.env` — pinned inputs (pylon installer, MSYS2 packages, OpenCV)
- `build-windows/check-dlls.ps1` / `build-windows/baseline-dlls.txt` — DLL drift check

## 1) pylon installer is a WiX Burn bundle (not a plain SDK archive)

**Symptoms**

- Early unpack attempts did not produce a usable `C:\pylonSDK` tree containing
  `Development/include/pylonc/PylonC.h`.
- Running the Basler installer with Burn `/extract` was rejected by the bundle
  UI (`exit 1639`).
- Silent install (`/install /quiet /norestart`) on the disposable runner
  installed software but did **not** leave the required Development/SDK files in
  the copied tree (`PylonC.h` missing under the installed pylon root).

**What was tried**

- `0ed6aee` — unpack installer in CI (7-Zip + `msiexec /a`).
- `fa715f1` — treat installer as WiX Burn bundle; use `/extract`/`/layout`.
- `4cb7223` — plan B: silent install on the disposable runner, then copy the
  installed tree (with Burn log on failure).

**Why it was not enough**

The silent install selected default features only, which could omit Development
components. Copying the installed tree therefore missed `PylonC.h`/SDK files
required by `build-windows.ps1` and the CGO build.

## 2) `PylonC.h` missing after install / wrong Package Cache sweep

**Symptoms**

- `PylonC.h missing from the installed tree; sweeping the Burn package cache ...`
- `msiexec /a` on cached MSIs returned warnings/errors such as `exit 1603`.
- Build still failed with `FAIL: PylonC.h not found under C:\pylonSDK after unpack`.

**What was tried**

- `4d23e4a` — sweep `C:\ProgramData\Package Cache` and admin-install every MSI,
  then merge into `C:\pylonSDK`.

**Root cause**

The Burn Package Cache on `windows-2022` contains many unrelated runner MSIs
(441 in the failing run), not just Basler pylon payloads. Blindly
admin-installing all of them is noisy/wrong and produced 1603 for non-applicable
packages; it also did not reliably yield the needed SDK layout.

**Fix**

- `083f8da` — extract **targeted** pylon payload MSIs directly from the Burn
  bundle and admin-install only those.

How the fix works:

1. Parse the installer PE `.wixburn` section to locate the UX CAB (container 0)
   and attached CAB (container 1, after Authenticode signature).
2. Extract the UX CAB with the runner's preinstalled 7-Zip and read the Burn
   manifest (`manifest.xml`) to map payload `SourcePath` (`aN`) to real MSI file
   names.
3. Extract the attached CAB and select only the MSIs needed by this build:
   - `SDKs_x64.msi` (`PylonC.h`, headers/libs metadata)
   - runtime/transport/GenTL/driver MSIs required for the bundled runtime
     (`Pylon_Core_Runtime_Environment_x64.msi`, `Pylon_C_Runtime_Environment_x64.msi`,
     `Pylon_DataProcessing_Runtime_Environment_x64.msi`,
     `USB_Transport_Layer_x64.msi`, `U3V_x64.msi`,
     `GigE_Transport_Layer_x64.msi`, `GEV_x64.msi`,
     `CamEmu_Transport_Layer_x64.msi`, `GenTL_Consumer_x64.msi`,
     `GenTL_Producer_USB_x64.msi`, `GenTL_Producer_GigE_x64.msi`,
     `Redist_Drivers_x64.msi`)
4. `msiexec /a <msi> /qn TARGETDIR=<stage>` for only these MSIs.
5. Locate the staged SDK root (`pylonc/PylonC.h` + `Runtime`/`Development`) and
   `robocopy` it to `C:\pylonSDK`.
6. Bump SDK cache key to `pylonsdk-${{ steps.pins.outputs.pylonsha }}-v6` to
   avoid reusing stale/incomplete cached trees.

## 3) MinGW link failure: Basler MSVC `.lib` files are incompatible

**Symptoms**

- ucrt64 MinGW link failed with errors consistent with:
  - `skipping incompatible ... .lib`
  - `file format not recognized`
- Unresolved pylon C symbols (e.g. PylonC API symbols) during `go build`.

**Root cause**

The workflow copied Basler SDK MSVC-format import libraries (`PylonC_v10.lib`,
`PylonBase_*.lib`, `PylonUtility_*.lib`) and renamed them to
`pylonc.lib`/`pylonbase.lib`/`pylonutility.lib`. The Windows build links with
ucrt64 MinGW GCC, which cannot use those MSVC import libraries.

**Fix**

- `a518db9` — generate MinGW-compatible import libraries from the unpacked pylon
  runtime DLLs.
- `f63558a` — derive all three import libs into **both** link-search locations
  and verify them before build.

How the fix works:

- Add `mingw-w64-ucrt-x86_64-tools-git` (provides `gendef`).
- For `PylonC`, `PylonBase`, `PylonUtility`:
  - pick the matching runtime DLL (prefer `Runtime\x64`).
  - generate a `.def` (`gendef`, fallback to `objdump -p` export parsing).
  - build a MinGW import lib with `dlltool` (`-m i386:x86-64`).
  - verify required exports with `nm` (for PylonC: `PylonInitialize`,
    `PylonCreateDeviceByIndex`).
- Write libs to both:
  - `C:\opencv\pylon-compat` (used by CGO `-L`)
  - `C:\pylonSDK\Development\Lib\x64` (used by cgo directives)
- Bump pylon SDK cache key when import-lib generation logic changes (v2/v3/v5/v6
  across iterations) so stale MSVC libs are not reused.

## 4) Go module/build caches not saved on failure

**Symptom**

A failed Windows run could lose useful Go cache state, slowing the next debug
iteration.

**Fix**

- `860436e` — always save Go caches (and move icon generation after payload
  build where appropriate).

## 5) MSYS2 shell could not see workspace/pins

**Symptoms**

- `pins-win.env` / workspace paths were not visible in the MSYS2 shell context
  as expected.
- Build steps needed stable Windows paths.

**Fix**

- `ec2ae9f` — stage pins to `C:\` for the MSYS2 shell.
- `09280aa` — `cd` to workspace in the MSYS2 shell; always save SDK/OpenCV
  caches.

## 6) Redundant runner installs / unnecessary workflow steps

**Symptoms / waste**

- Workflow installed Inno Setup even though `windows-2022` already provides it.
- Workflow downloaded/pinned a Go toolchain even though `windows-2022` already
  provides Go.
- Duplicate pre-link `nm` validation and unused pin variables made the workflow
  harder to maintain.

**Fix**

- `a92d014` — simplify workflow:
  - remove Inno Setup install step; resolve preinstalled `ISCC.exe`.
  - remove pinned Go install/SHA verification; use runner `go version` for cache key.
  - remove unused pins (`GO_VERSION`, `GO_SHA256`, `INNO_VERSION`,
    `INNO_SHA256`, `WIN_RUNNER`).
  - keep only required MSYS2 packages (`steps.pins.outputs.msys2packages`).

## 7) Inno Setup directive error: `OutputBaseName`

**Symptom**

ISCC (Inno Setup 6.7.1, preinstalled on `windows-2022`) failed:

```text
Error on line 33 in ...\build-windows\live-control.iss: Unrecognized [Setup] section directive "OutputBaseName"
Compile aborted.
```

**Root cause**

The script used `OutputBaseName`, which is not a valid Inno Setup 6 `[Setup]`
directive.

**Fix**

- `f695383` — change to `OutputBaseFilename`:

```iss
OutputBaseFilename=Micalys-LiveControl-Setup-{#AppVersion}
```

## Verification checklist

After pushing fixes, run **Actions -> build-windows -> Run workflow** on `main`
and confirm:

- `Unpack the pylon SDK from the installer` selects the expected MSIs and reports
  `pylon SDK root: ...`.
- `C:\pylonSDK\Development\include\pylonc\PylonC.h` exists.
- Import-lib generation logs `generated pylonc.lib (MinGW) <- ...` (and base/utility).
- `nm` sanity check finds `PylonInitialize` / `PylonCreateDeviceByIndex`.
- `go build` links successfully.
- Inno Setup resolves `ISCC.exe` and compiles
  `Micalys-LiveControl-Setup-<version>.exe`.
- DLL drift check passes (or intentionally updates baseline when payload changes).

## Notes

- The pylon SDK cache key is intentionally versioned (`v6` currently). Bump it
  whenever SDK extraction/import-lib logic changes, otherwise Actions cache may
  reuse an incomplete or incompatible `C:\pylonSDK`/`C:\opencv\pylon-compat`.
- Do not sweep `C:\ProgramData\Package Cache` for MSIs on GitHub runners; it
  contains unrelated packages. Extract only the required payloads from the
  pinned Basler Burn bundle.
