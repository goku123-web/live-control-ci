# Windows build-machine setup — all libraries, one document

Everything that must be installed **once** on a Windows PC to build and run
Micalys Live Control locally. After this, see [`RUN_WINDOWS.md`](RUN_WINDOWS.md)
(day-to-day running) and [`BUILD_EXE.md`](BUILD_EXE.md) (packaging the ZIP).

| # | Component | Ends up at | Source |
|---|---|---|---|
| 1 | Go (≥ 1.26.4) | `C:\Program Files\Go` | go.dev MSI |
| 2 | MSYS2 (ucrt64 gcc, ffmpeg, x264, cmake, ninja, git) | `C:\msys64\ucrt64` | msys2.org + pacman |
| 3 | **OpenCV 4.6.0 (built from source)** | `C:\opencv\build\install` | this doc, §3 |
| 4 | Basler pylon SDK (+ `C:\pylonSDK` junction, `pylon-compat` libs) | `C:\Program Files\Basler\pylon`, `C:\pylonSDK`, `C:\opencv\pylon-compat` | Basler installer + this doc, §4 |
| 5 | Mesa software OpenGL — **VMs only** | run folder | §5 |

> Why OpenCV is built from source: gocv v0.31 requires exactly OpenCV 4.6.0,
> and MSYS2 no longer ships any 4.x package (its current opencv is 5.x,
> which gocv cannot compile against). Building it ourselves once also gives
> us the exact `C:/opencv/build/install` layout gocv expects on Windows.
> Full incident report in [Appendix A](#appendix-a--the-opencv-5-problem-what-broke-and-why-460-fixes-it).
>
> Do **not** run `pacman -S mingw-w64-ucrt-x86_64-opencv` — wrong version.

---

## 1. Go

Download the `windows-amd64` `.msi` from https://go.dev/dl/ (1.26.4 or
newer) and install with defaults. Reopen PowerShell afterwards.

## 2. MSYS2 + packages

Install MSYS2 from https://github.com/msys2/msys2-installer/releases
(any dated `msys2-x86_64-*.exe`, default `C:\msys64`).

Open the **blue "MSYS2 UCRT64"** terminal (⚠️ UCRT64 — not MSYS, not
MINGW64, not CLANG64; every command below assumes it) and run:

```bash
pacman -Syu      # first update; close + reopen the window if asked, then:
pacman -Su
pacman -S --needed --noconfirm mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-pkgconf mingw-w64-ucrt-x86_64-cmake mingw-w64-ucrt-x86_64-ninja mingw-w64-ucrt-x86_64-git mingw-w64-ucrt-x86_64-ffmpeg mingw-w64-ucrt-x86_64-x264
```

- gcc also provides `objdump` (via binutils) — used later by the packaging script.
- **ffmpeg + x264** are the app's own streaming stack (the encoder is
  requested by name `libx264`; the MSYS2 build includes it).
- Type these commands by hand or paste via Notepad — pasting directly from
  a browser can glue lines together with invisible characters.

Verify: `gcc --version` answers in the UCRT64 window.

## 3. OpenCV 4.6.0 from source (~30–60 min, once)

Still in the **blue UCRT64 window**, one command at a time:

```bash
mkdir -p /c/opencv/src
```
```bash
cd /c/opencv/src
```
```bash
git clone --depth 1 --branch 4.6.0 https://github.com/opencv/opencv.git
```
```bash
git clone --depth 1 --branch 4.6.0 https://github.com/opencv/opencv_contrib.git
```

Verify both clones completed (each ends with `Checking out files ... done.`):
```bash
ls /c/opencv/src/opencv_contrib/modules   # must list aruco, face, xfeatures2d, ...
```

Configure (full absolute paths on purpose — `~` resolves differently in
different shells and caused lost builds before):

```bash
cmake -S C:/opencv/src/opencv -B C:/opencv/build -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=C:/opencv/build/install -DOPENCV_EXTRA_MODULES_PATH=C:/opencv/src/opencv_contrib/modules -DBUILD_SHARED_LIBS=ON -DBUILD_LIST=core,imgproc,imgcodecs,videoio,highgui,video,objdetect,features2d,calib3d,dnn,photo,face,xfeatures2d,plot,tracking,img_hash,bgsegm,aruco,wechat_qrcode,ximgproc -DWITH_FFMPEG=OFF -DWITH_GSTREAMER=OFF -DWITH_VTK=OFF -DWITH_QT=OFF -DWITH_IPP=OFF -DWITH_OPENCL=OFF -DWITH_TBB=OFF -DBUILD_TESTS=OFF -DBUILD_PERF_TESTS=OFF -DBUILD_EXAMPLES=OFF -DBUILD_DOCS=OFF -DBUILD_JAVA=OFF -DBUILD_opencv_python2=OFF -DBUILD_opencv_python3=OFF
```

Check the end of the output: must say **`Configuring done`** and
**`Generating done`**, with "To be built" including the contrib modules
(`aruco face xfeatures2d ximgproc …`). CMake *warnings* (CMP0218 etc.) are
harmless. Any **`CMake Error`** = stop and fix before continuing.

Build (thousands of green ninja lines, 30–60 min — normal):

```bash
cmake --build C:/opencv/build --parallel
```

Install:

```bash
cmake --install C:/opencv/build
```

Verify — this must print `bin include lib` (plus `x64` on some layouts):

```bash
ls C:/opencv/build/install
```

Notes baked into the configure line:

- `BUILD_LIST` = exactly the modules gocv v0.31 links (contrib included —
  `face`, `aruco`, `ximgproc` etc. live in `opencv_contrib`).
- `WITH_FFMPEG/GSTREAMER/VTK/QT/OFF` — keeps the build lean and
  dependency-free; webcam capture uses Windows' native backends, and the
  app's streaming uses the MSYS2 ffmpeg, independent of OpenCV's.
- After a successful build you can zip `C:\opencv` and unzip it on the
  next build machine to skip this section entirely (plus re-do §4's
  `pylon-compat` step).

## 4. Basler pylon SDK

1. Install the **pylon Software Suite for Windows** (free) from
   https://www.baslerweb.com/en/sales-support/downloads/downloads-software/
   — during install, **check the SDK / Development components** (headers +
   import libraries are required). Default location:
   `C:\Program Files\Basler\pylon`.
2. Create the space-free junction (cgo cannot quote `Program Files`), in
   PowerShell:

   ```powershell
   New-Item -ItemType Junction -Path C:\pylonSDK -Target "C:\Program Files\Basler\pylon"
   ```

3. Create the unversioned link-name copies our `CGO_LDFLAGS` reference
   (PowerShell):

   ```powershell
   New-Item -ItemType Directory -Force -Path C:\opencv\pylon-compat | Out-Null
   Get-ChildItem C:\pylonSDK -Recurse -Filter *.lib | Where-Object Name -imatch '^PylonBase'     | Select-Object -First 1 | Copy-Item -Destination C:\opencv\pylon-compat\pylonbase.lib
   Get-ChildItem C:\pylonSDK -Recurse -Filter *.lib | Where-Object Name -imatch '^PylonUtility' | Select-Object -First 1 | Copy-Item -Destination C:\opencv\pylon-compat\pylonutility.lib
   ```

   (`pylonc` itself is linked via the `#cgo windows` directives in
   `internal/camera/basler/*.go`, pointing at the same junction.)

## 5. Mesa software OpenGL — only for VMs without GPU

The Fyne window needs OpenGL. On a virtual machine without GPU drivers it
hangs or never appears. Fix: CPU-rendered OpenGL.

1. Download `mesa3d-…-release-msvc.7z` from
   https://github.com/pal1000/mesa-dist-win/releases
2. Extract (7-Zip: `winget install 7zip.7zip`) and copy the **x64
   `opengl32.dll`** into the folder you run the exe from (Windows prefers
   a local `opengl32.dll` over the system one).
3. Set `$env:GALLIUM_DRIVER = "llvmpipe"` (see `RUN_WINDOWS.md`).

## 6. Final verification checklist

```powershell
go version                                   # ≥ 1.26.4
& C:\msys64\ucrt64\bin\gcc.exe --version     # answers
Test-Path C:\opencv\build\install\include\opencv2\opencv.hpp   # True
Get-ChildItem C:\opencv\build\install -Recurse -Filter libopencv_core*.dll.a | Select-Object -First 1 -ExpandProperty FullName   # prints a path
Get-ChildItem C:\pylonSDK -Recurse -Filter PylonC.h | Where-Object FullName -match pylonc   # prints the header path
Test-Path C:\opencv\pylon-compat\pylonbase.lib   # True
```

All green → continue with [`RUN_WINDOWS.md`](RUN_WINDOWS.md).

---

## Appendix A — The OpenCV 5 problem: what broke, and why 4.6.0 fixes it

Record of the actual incident on the first Windows build machine (fixing it
required **no source changes** — only the right OpenCV on disk).

### What broke with MSYS2 OpenCV 5.1.0 + gocv v0.31.0

| # | Failure | Root cause |
|---|---|---|
| 1 | gocv can't find its expected paths/libs via normal env builds | gocv v0.31 **hardcodes** the Windows layout `C:/opencv/build/install/...` with `-lopencv_*460`-style names and its own header tree. MSYS2's OpenCV 5 installs nothing of the sort: headers under `...\include\opencv5`, libs like `libopencv_core-501.dll`, pkg-config `opencv5.pc` — a 5.x layout, not the 4.x one gocv expects |
| 2 | `fatal error: opencv2/opencv.hpp: No such file or directory` in the gocv cgo compile | with `PATH`/`CGO_*` pointed at the MSYS2 OpenCV 5 tree, the C++ side looks in the wrong include root (no `opencv2/` there — OpenCV 5 renamed it) |
| 3 | C++ wrapper/ABI mismatches (e.g. errors around `TrackerGOTURN` / HOG API shape) when includes/libs were *forced* at OpenCV 5 | gocv v0.31's generated wrappers are written against the OpenCV 4 C++ API; several signatures changed in 5 — **no include-path fix can make gocv v0.31 compile against OpenCV 5** |
| 4 | "just downgrade via pacman to 4.6" — impossible | MSYS2's current repos carry only `mingw-w64-ucrt-x86_64-opencv 5.1.0`. The package archive holds 4.11–4.13 builds, **not 4.6.0**, and those archived 4.x builds were linked against older ffmpeg/abseil/VTK/Ogre DLLs that current packages no longer match — installing one drags a cascade of versioned-soname pins. Dead end |

### Why the source-built 4.6.0 (§3 of this doc) fixes all four

- It produces exactly the `…460` import libs/DLLs gocv v0.31's Windows
  defaults reference (`libopencv_core460.dll.a` / `libopencv_core460.dll`),
  installed at the exact `C:/opencv/build/install` prefix gocv expects —
  failures #1 and #2 disappear, with **shorter** `CGO_LDFLAGS`.
- Same major version (4) as the wrappers → no C++ ABI mismatches (#3).
- Self-built from the official 4.6.0 tag → not beholden to what MSYS2
  ships or archived (#4), and it depends on nothing outside its own tree
  (ffmpeg/gstreamer/vtk/qt compiled off — see the `BUILD_LIST` rationale).

Result on the incident machine: `go build ./cmd` succeeded and `go run
./cmd` reached app startup (SQLite / WebRTC / server init). The remaining
runtime problems were **environmental** — OpenGL/WGL in a GPU-less VM
(fixed by Mesa llvmpipe, §5) and port conflicts — none related to OpenCV.

> Take-away for the future: **the OpenCV version is coupled to the gocv
> version pinned in `go.mod`.** Upgrading gocv (latest supports OpenCV
> 4.13) would allow a newer OpenCV — but then every platform must move
> together (the Linux build box also compiles gocv against its system
> OpenCV 4.6). Until then: OpenCV **4.6.0**, exactly.

