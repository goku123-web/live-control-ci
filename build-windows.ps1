# Build the portable Windows app (single script): folder + zip you can copy to another Windows 10+ PC.
# Mirrors the idea of build-deb.sh: run once, get a ready-to-run package in dist\.
#
# Usage (PowerShell):
#   .\build-windows.ps1
# Optional:
#   .\build-windows.ps1 -MSYS2 "C:\msys64" -PylonDir "C:\Program Files\Basler\pylon"
#
# Prerequisites (manual, one time):
#   - Go (https://go.dev/dl) installed and "go" in PATH (or default C:\Program Files\Go\bin\go.exe)
#   - MSYS2 installed (https://www.msys2.org). You must have built/installed OpenCV 4.6 (mingw-w64 ucrt64)
#     into C:\opencv\build\install with the 460-named libs (libopencv_*460.dll.a), because gocv v0.31 expects that.
#     This repo's normal dev flow also needs: C:\msys64\ucrt64\bin on PATH, GCC available there.
#   - Basler Pylon 9 SDK installed (https://www.baslerweb.com) with Development components (for headers/libs).
#   - pylon compatibility libs copied to C:\opencv\pylon-compat as: pylonc.lib, pylonbase.lib, pylonutility.lib
#     (e.g. copy from C:\pylonSDK\Development\Lib\x64\PylonC_v10.lib -> pylonc.lib etc.) if your link step needs them.
#     Adjust the CGO_LDFLAGS section below if your machine differs.
#
# Output:
#   dist\Micalys-LiveControl-win64\        (portable folder)
#   dist\Micalys-LiveControl-win64.zip     (same contents, zipped)
#
# Run on another PC: extract the zip, double-click "Micalys Live Control.bat" (not the exe directly).

param(
    [string]$MSYS2 = "C:\msys64",
    [string]$PylonDir
)

$ErrorActionPreference = "Stop"

# Version stamp for the zip name. CI passes WIN_VERSION (the git tag);
# locally it falls back to "dev" — set $env:WIN_VERSION="1.2.3" to stamp
# a local build. Invalid filename characters become underscores.
$Version = if ($env:WIN_VERSION -and $env:WIN_VERSION.Trim() -ne "") {
    ($env:WIN_VERSION.Trim() -replace '[^0-9A-Za-z.+-]', '_')
} else { "dev" }

function Write-Step([string]$msg) {
    Write-Host ""
    Write-Host "=== $msg ===" -ForegroundColor Cyan
}

function Fail([string]$msg) {
    Write-Host "FAIL: $msg" -ForegroundColor Red
    exit 1
}

function Need([bool]$ok, [string]$msg) {
    if (-not $ok) { Fail $msg }
}

# --- Find repo root (folder that contains go.mod, or live-control subfolder) ---
Write-Step "Step 1: find project folder"
$repo = $PSScriptRoot
if (-not (Test-Path (Join-Path $repo "go.mod"))) {
    if (Test-Path (Join-Path $repo "live-control\go.mod")) {
        $repo = Join-Path $repo "live-control"
    }
}
Need (Test-Path (Join-Path $repo "go.mod")) "Could not find go.mod near this script. Put build-windows.ps1 in the repo root (next to go.mod or next to the live-control folder)."
Write-Host "Project folder: $repo"

Set-Location $repo

# --- Find Go ---
Write-Step "Step 2: find Go"
$goExe = $null
$g = Get-Command go -ErrorAction SilentlyContinue
if ($g) { $goExe = $g.Source }
elseif (Test-Path "C:\Program Files\Go\bin\go.exe") { $goExe = "C:\Program Files\Go\bin\go.exe" }
Need ($null -ne $goExe) "Go is not installed or not on PATH. Install from https://go.dev/dl and reopen PowerShell."
& $goExe version
Need ($LASTEXITCODE -eq 0) "go version failed."

# --- Find MSYS2 tools (gcc) ---
Write-Step "Step 3: check MSYS2 and GCC"
$mingwBin = Join-Path $MSYS2 "ucrt64\bin"
Need (Test-Path (Join-Path $mingwBin "gcc.exe")) "Cannot find GCC at $mingwBin\gcc.exe. Install MSYS2 and the UCRT64 toolchain (e.g. run in MSYS2: pacman -S --needed mingw-w64-ucrt-x86_64-gcc)."
$gcc = Join-Path $mingwBin "gcc.exe"
$gpp = Join-Path $mingwBin "g++.exe"
Need (Test-Path $gpp) "Cannot find g++.exe at $gpp."

# --- Check OpenCV 4.6 install (what gocv v0.31 expects) ---
Write-Step "Step 4: check OpenCV 4.6 (custom install)"
$opencvInclude = "C:\opencv\build\install\include\opencv2\opencv.hpp"
$opencvLibDir = "C:\opencv\build\install\x64\mingw\lib"
$opencvBinDir = "C:\opencv\build\install\x64\mingw\bin"
Need (Test-Path $opencvInclude) "Missing $opencvInclude. You need OpenCV 4.6.0 built/installed for MinGW to C:\opencv\build\install (see project notes)."
Need (Test-Path (Join-Path $opencvLibDir "libopencv_core460.dll.a")) "Missing libopencv_core460.dll.a in $opencvLibDir. OpenCV 4.6 install looks incomplete or wrong version."
Write-Host "OpenCV 4.6 headers/libs look present."

# --- Check pylon SDK (for headers at build time) ---
Write-Step "Step 5: check Basler Pylon SDK"
if (-not $PylonDir -or $PylonDir.Trim() -eq "") {
    if (Test-Path "C:\pylonSDK") { $PylonDir = "C:\pylonSDK" }
    if (-not $PylonDir -and (Test-Path "C:\Program Files\Basler")) {
        $cand = Get-ChildItem "C:\Program Files\Basler" -Directory -Filter "pylon*" -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($cand) { $PylonDir = $cand.FullName }
    }
}
Need (-not [string]::IsNullOrWhiteSpace($PylonDir) -and (Test-Path $PylonDir)) "Could not find Basler Pylon SDK. Install it (with Development files) or pass -PylonDir."
$pylonHeader = Get-ChildItem $PylonDir -Recurse -Depth 6 -Filter "PylonC.h" -ErrorAction SilentlyContinue |
    Where-Object { $_.FullName -match "\\pylonc\\" } | Select-Object -First 1
Need ($null -ne $pylonHeader) "PylonC.h not found under $PylonDir. Install the SDK Development components."
$pylonInc = $pylonHeader.Directory.Parent.FullName
Write-Host "Pylon include dir: $pylonInc"

# --- Optional: pylon compat libs folder (common in this project setup) ---
$pylonCompat = "C:\opencv\pylon-compat"
if (-not (Test-Path (Join-Path $pylonCompat "pylonc.lib"))) {
    Write-Host "Note: $pylonCompat\pylonc.lib not found. If your build links fail, create that folder and copy Pylon .lib files (see script comments)." -ForegroundColor Yellow
}

# --- Build the exe ---
Write-Step "Step 6: build live-control.exe"
$payload = Join-Path $repo "dist\Micalys-LiveControl-win64"
$exePath = Join-Path $payload "live-control.exe"
if (Test-Path $payload) { Remove-Item $payload -Recurse -Force }
New-Item -ItemType Directory -Path $payload | Out-Null

# Use forward slashes in env vars to avoid quoting issues with backslashes.
$msysFwd = $MSYS2.Replace('\', '/')
$opencvIncludeFwd = "C:/opencv/build/install/include"
$opencvLibFwd = "C:/opencv/build/install/x64/mingw/lib"
$pylonIncFwd = $pylonInc.Replace('\', '/')
$pylonCompatFwd = "C:/opencv/pylon-compat"
$pylonRuntimeX64 = Join-Path $PylonDir "Runtime\x64"
if (-not (Test-Path $pylonRuntimeX64)) { $pylonRuntimeX64 = Join-Path $PylonDir "Runtime" }

$env:PATH = "$mingwBin;$env:PATH"
$env:CGO_ENABLED = "1"
$env:CC = $gcc
$env:CXX = $gpp
# Tell gocv (customenv) where OpenCV 4.6 is installed.
$env:CGO_CPPFLAGS = "-IC:/opencv/build/install/include"
# Link OpenCV 4.6 + pylon compat libs + flann (common fix from this repo history).
$env:CGO_LDFLAGS = "-LC:/opencv/build/install/x64/mingw/lib -lopencv_core460 -lopencv_face460 -lopencv_videoio460 -lopencv_imgproc460 -lopencv_highgui460 -lopencv_imgcodecs460 -lopencv_objdetect460 -lopencv_features2d460 -lopencv_video460 -lopencv_dnn460 -lopencv_xfeatures2d460 -lopencv_plot460 -lopencv_tracking460 -lopencv_img_hash460 -lopencv_calib3d460 -lopencv_bgsegm460 -lopencv_photo460 -lopencv_aruco460 -lopencv_wechat_qrcode460 -lopencv_ximgproc460 -lopencv_flann460 -LC:/opencv/pylon-compat -lpylonbase -lpylonutility -lpylonc"

Write-Host "Running: go build -tags customenv -ldflags '-s -w -H windowsgui' ..."
Push-Location $repo
try {
    & $goExe build -tags customenv -trimpath -ldflags "-s -w -H windowsgui" -o $exePath (Join-Path $repo "cmd")
} finally {
    Pop-Location
}
Need ($LASTEXITCODE -eq 0) "go build failed. Read the errors above (often missing OpenCV 4.6 libs or wrong CGO_LDFLAGS)."
Need (Test-Path $exePath) "Build finished but $exePath was not created."
$mb = [math]::Round((Get-Item $exePath).Length / 1MB, 1)
Write-Host "Built: $exePath ($mb MB)"

# --- Copy runtime DLLs: ONLY the exact list requested (from verified working package) ---
Write-Step "Step 7: copy required DLLs next to the exe (working set)"

$opencvNeeded = @("calib3d","core","dnn","features2d","flann","highgui","imgcodecs","imgproc","objdetect","photo","video","videoio")
foreach ($m in $opencvNeeded) {
    foreach ($nm in @("libopencv_${m}460.dll","opencv_${m}460.dll")) {
        $src = Join-Path $opencvBinDir $nm
        if (Test-Path $src) { Copy-Item $src $payload -Force; break }
    }
}
Get-ChildItem $opencvBinDir -Filter "opencv_videoio_ffmpeg*.dll" -ErrorAction SilentlyContinue | ForEach-Object { Copy-Item $_.FullName $payload -Force }
Get-ChildItem $opencvBinDir -Filter "opencv_videoio_msmf*.dll" -ErrorAction SilentlyContinue | ForEach-Object { Copy-Item $_.FullName $payload -Force }

foreach ($d in @("libgcc_s_seh-1.dll","libstdc++-6.dll","libwinpthread-1.dll","libgomp-1.dll")) {
    $src = Join-Path $mingwBin $d
    if (Test-Path $src) { Copy-Item $src $payload -Force }
}
foreach ($name in @("avcodec-*.dll","avformat-*.dll","avutil-*.dll","swscale-*.dll","swresample-*.dll")) {
    Get-ChildItem $mingwBin -Filter $name -ErrorAction SilentlyContinue | ForEach-Object { Copy-Item $_.FullName $payload -Force }
}

$mesaDlls = @("opengl32.dll","libgallium_wgl.dll","libLLVM-23.dll","libSPIRV-Tools.dll","libzstd.dll","libxml2-16.dll","libz-1.dll","zlib1.dll","libffi-8.dll","libiconv-2.dll","libintl-8.dll","libsystre-0.dll","libtre-5.dll","libbrotlicommon.dll","libbrotlidec.dll","libbrotlienc.dll","libbz2-1.dll","libcairo-2.dll","libcairo-gobject-2.dll","libdatrie-1.dll","libdav1d-7.dll","libdeflate.dll","libexpat-1.dll","libfontconfig-1.dll","libfreetype-6.dll","libfribidi-0.dll","libgdk_pixbuf-2.0-0.dll","libgio-2.0-0.dll","libglib-2.0-0.dll","libgmodule-2.0-0.dll","libgobject-2.0-0.dll","libgraphite2.dll","libgsm.dll","libharfbuzz-0.dll","libhwy.dll","libIex-3_5.dll","libIlmThread-3_5.dll","libImath-3_2.dll","libjbig-0.dll","libjpeg-8.dll","libjxl_cms.dll","libjxl.dll","libjxl_threads.dll","liblc3-1.dll","liblcms2-2.dll","libLerc.dll","liblzma-5.dll","libmp3lame-0.dll","libmpg123-0.dll","libogg-0.dll","libopencore-amrnb-0.dll","libopencore-amrwb-0.dll","libOpenEXR-3_5.dll","libOpenEXRCore-3_5.dll","libopenjp2-7.dll","libopenjph-0.33.dll","libopus-0.dll","libpango-1.0-0.dll","libpangocairo-1.0-0.dll","libpangoft2-1.0-0.dll","libpangowin32-1.0-0.dll","libpcre2-8-0.dll","libpixman-1-0.dll","libpng16-16.dll","librav1e.dll","librsvg-2-2.dll","libsharpyuv-0.dll","libsoxr.dll","libspeex-1.dll","libSvtAv1Enc-4.dll","libthai-0.dll","libtheoradec-2.dll","libtheoraenc-2.dll","libtiff-6.dll","libva.dll","libva_win32.dll","libvorbis-0.dll","libvorbisenc-2.dll","libvpl-2.dll","libvpx-1.dll","libwebp-7.dll","libwebpmux-3.dll","libx264-165.dll","libx265-217.dll","libzvbi-0.dll","xvidcore.dll")
foreach ($d in $mesaDlls) {
    $src = Join-Path $mingwBin $d
    if (Test-Path $src) { Copy-Item $src $payload -Force }
}

$pylonKeepPattern = '(?i)^(pylonc|pylonbase|pylonutility|pylontl_|pylongige|pylonusb|pylongtc|pyloncamuemu|pyloncamemu)'
if (Test-Path $pylonRuntimeX64) {
    $allPylonDlls = Get-ChildItem $pylonRuntimeX64 -Filter "*.dll" -ErrorAction SilentlyContinue
    foreach ($f in $allPylonDlls) { if ($f.Name -match $pylonKeepPattern) { Copy-Item $f.FullName $payload -Force } }
    foreach ($f in $allPylonDlls) { if ($f.Name -match '(?i)^(GenApi|GCBase|NodeMapData|XmlParser|MathParser|Log_|log4cpp|uxapi|gxapi)') { Copy-Item $f.FullName $payload -Force } }
}
foreach ($d in @("libaom.dll","libbrotlicommon.dll","libbrotlidec.dll","libbrotlienc.dll","libbz2-1.dll","libcairo-2.dll","libcairo-gobject-2.dll","libdatrie-1.dll","libdav1d-7.dll","libdeflate.dll","libexpat-1.dll","libffi-8.dll","libfontconfig-1.dll","libfreetype-6.dll","libfribidi-0.dll","libgdk_pixbuf-2.0-0.dll","libgio-2.0-0.dll","libglib-2.0-0.dll","libgmodule-2.0-0.dll","libgobject-2.0-0.dll","libgraphite2.dll","libgsm.dll","libharfbuzz-0.dll","libhwy.dll","libIex-3_5.dll","libIlmThread-3_5.dll","libImath-3_2.dll","libjbig-0.dll","libjpeg-8.dll","libjxl_cms.dll","libjxl.dll","libjxl_threads.dll","liblc3-1.dll","liblcms2-2.dll","libLerc.dll","liblzma-5.dll","libmp3lame-0.dll","libmpg123-0.dll","libogg-0.dll","libopencore-amrnb-0.dll","libopencore-amrwb-0.dll","libOpenEXR-3_5.dll","libOpenEXRCore-3_5.dll","libopenjp2-7.dll","libopenjph-0.33.dll","libopus-0.dll","libpango-1.0-0.dll","libpangocairo-1.0-0.dll","libpangoft2-1.0-0.dll","libpangowin32-1.0-0.dll","libpcre2-8-0.dll","libpixman-1-0.dll","libpng16-16.dll","librav1e.dll","librsvg-2-2.dll","libsharpyuv-0.dll","libsoxr.dll","libspeex-1.dll","libSvtAv1Enc-4.dll","libthai-0.dll","libtheoradec-2.dll","libtheoraenc-2.dll","libtiff-6.dll","libva.dll","libva_win32.dll","libvorbis-0.dll","libvorbisenc-2.dll","libvpl-2.dll","libvpx-1.dll","libwebp-7.dll","libwebpmux-3.dll","libx264-165.dll","libx265-217.dll","libzvbi-0.dll","xvidcore.dll")) {
    $src = Join-Path $mingwBin $d
    if (Test-Path $src) { Copy-Item $src $payload -Force }
}
foreach ($d in @("Basler.Pylon.ExternC.dll","FirmwareUpdate_MD_VC142_v3_5_Basler_pylon_v1.dll","PylonDataProcessing_v5.dll","PylonDataProcessingCore_v7.dll","PylonDataProcessingGui_v7.dll","PylonGUI_v12.dll","PylonUtilityPcl_v12.dll","uxtopapi_v9.dll")) {
    $src = Join-Path $pylonRuntimeX64 $d
    if (Test-Path $src) { Copy-Item $src $payload -Force }
}

$gentlDirsCopied = @()
if (Test-Path $PylonDir) {
    $ctiFiles = Get-ChildItem $PylonDir -Recurse -Depth 10 -Filter "*.cti" -ErrorAction SilentlyContinue | Where-Object { $_.FullName -notmatch "(?i)\\cxp\\" -and $_.FullName -notmatch "(?i)coax" } | Select-Object -First 40
    foreach ($cti in $ctiFiles) {
        $destDir = Join-Path $payload ("gentl\" + $cti.Directory.Name)
        if (-not (Test-Path $destDir)) { Copy-Item $cti.Directory.FullName $destDir -Recurse -Force; $gentlDirsCopied += ("gentl\" + $cti.Directory.Name) }
    }
}
if ($gentlDirsCopied.Count -gt 0) { Write-Host "Copied GenTL producer folders: $($gentlDirsCopied -join ', ')" } else { Write-Host "Warning: No .cti files copied." -ForegroundColor Yellow }

$usbDriverMsi = Join-Path $PylonDir "Development\Redist\Drivers\pylon_USB_Camera_Driver.msi"
if (-not (Test-Path $usbDriverMsi)) { $usbDriverMsi = "C:\Program Files\Basler\pylon\Development\Redist\Drivers\pylon_USB_Camera_Driver.msi" }
if (Test-Path $usbDriverMsi) {
    $driversDir = Join-Path $payload "drivers"
    if (-not (Test-Path $driversDir)) { New-Item -ItemType Directory -Path $driversDir | Out-Null }
    Copy-Item $usbDriverMsi (Join-Path $driversDir "pylon_USB_Camera_Driver.msi") -Force
    Write-Host "Copied USB camera driver MSI to drivers\pylon_USB_Camera_Driver.msi"
} else { Write-Host "Note: pylon_USB_Camera_Driver.msi not found (skipped)." -ForegroundColor Yellow }

# --- Copy INPUT template ---
Write-Step "Step 8: copy INPUT folder"
$inputSrc = Join-Path $repo "INPUT"
Need (Test-Path $inputSrc) "Missing INPUT folder at $inputSrc"
Copy-Item $inputSrc (Join-Path $payload "INPUT") -Recurse -Force

# Copy data_move.json explicitly if present (machine-specific calibration).
$dataMoveSrc = Join-Path $repo "INPUT\data_move.json"
if (Test-Path $dataMoveSrc) {
    Copy-Item $dataMoveSrc (Join-Path $payload "INPUT\data_move.json") -Force
    Write-Host "Copied INPUT\data_move.json"
} else {
    Write-Host "Note: INPUT\data_move.json not found in repo; copying only existing INPUT files." -ForegroundColor Yellow
}

# --- Create launcher .bat ---
Write-Step "Step 9: create launcher"
$gentlPathLine = ""
if ($gentlDirsCopied.Count -gt 0) {
    $gentlPathLine = ($gentlDirsCopied | ForEach-Object { "%~dp0" + $_ }) -join ";"
} else {
    $gentlPathLine = ""
}

$batLines = @(
    "@echo off",
    "rem Micalys Live Control launcher. Run this file, not live-control.exe directly.",
    "setlocal",
    'cd /d "%~dp0"',
    'set "LC_DATA=%APPDATA%\MicalysLiveControl"',
    'if not exist "%LC_DATA%\INPUT" mkdir "%LC_DATA%\INPUT"',
    'rem Copy default INPUT files only if missing (do not overwrite your data).',
    'xcopy "%~dp0INPUT\*" "%LC_DATA%\INPUT\" /E /Y /D >nul 2>&1',
    'set "INPUT_FOLDER=%LC_DATA%\INPUT"'
)
if ($gentlPathLine -ne "") {
    $batLines += "set `"GENICAM_GENTL64_PATH=$gentlPathLine`""
}
$batLines += @(
    'rem Software OpenGL (Mesa/llvmpipe) bundled for compatibility (fixes WGL/OpenGL driver errors).',
    'set "GALLIUM_DRIVER=llvmpipe"',
    'echo Starting Micalys Live Control... Logs: %LC_DATA%\live-control.log',
    '"%~dp0live-control.exe" >> "%LC_DATA%\live-control.log" 2>&1',
    'if errorlevel 1 (',
    '  echo.',
    '  echo The app exited with an error. Check the log file:',
    '  echo   %LC_DATA%\live-control.log',
    '  pause',
    ')'
)
$batContent = ($batLines -join "`r`n") + "`r`n"
[System.IO.File]::WriteAllText((Join-Path $payload "Micalys Live Control.bat"), $batContent, [System.Text.Encoding]::ASCII)

# --- Create README ---
$readmeLines = @(
    "Micalys Live Control - portable Windows package",
    "===============================================",
    "",
    "How to run:",
    "  Double-click: Micalys Live Control.bat",
    "  (Do NOT double-click live-control.exe directly.)",
    "",
    "Data and logs:",
    "  %APPDATA%\MicalysLiveControl\INPUT        (your copied INPUT files)",
    "  %APPDATA%\MicalysLiveControl\live-control.log",
    "",
    "Web UI (after start):",
    "  http://localhost:8080 (or the port shown in the app/logs)",
    "",
    "OpenGL/driver issues:",
    "  The launcher sets GALLIUM_DRIVER=llvmpipe (software OpenGL) using bundled Mesa DLLs.",
    "",
    "If the microscope stage uses a different COM port:",
    "  set SERIAL_PORT before running, e.g. add in the .bat: set ""SERIAL_PORT=COM7""",
    "",
    "Notes:",
    "  - Windows 10 or newer recommended.",
    "  - This folder is portable: copy the whole folder to another PC.",
    "  - If DLL errors appear on another PC, you may need to install the ""Microsoft Visual C++ Redistributable"" (x64) from Microsoft, or copy additional DLLs from your MSYS2 ucrt64\bin that match the error message."
)
$readmeContent = ($readmeLines -join "`r`n") + "`r`n"
[System.IO.File]::WriteAllText((Join-Path $payload "README.txt"), $readmeContent, [System.Text.Encoding]::ASCII)

Write-Host "Created: Micalys Live Control.bat and README.txt"

# --- Zip it ---
Write-Step "Step 10: create zip (version: $Version)"
$zipName = "Micalys-LiveControl-win64-$Version.zip"
$zipPath = Join-Path $repo "dist\$zipName"
if (Test-Path $zipPath) { Remove-Item $zipPath -Force }

$tarExe = Get-Command tar -ErrorAction SilentlyContinue
if ($tarExe -and (& tar --version 2>&1 | Select-Object -First 1) -match "bsdtar") {
    Push-Location (Join-Path $repo "dist")
    try {
        & tar -caf $zipName "Micalys-LiveControl-win64"
    } finally {
        Pop-Location
    }
} else {
    Compress-Archive -Path $payload -DestinationPath $zipPath
}
Need (Test-Path $zipPath) "Zip was not created."
$zipMb = [math]::Round((Get-Item $zipPath).Length / 1MB, 0)
Write-Host "Created: $zipPath ($zipMb MB)"

Write-Step "Done"
Write-Host "Portable folder: $payload"
Write-Host "Zip file:        $zipPath"
Write-Host ""
Write-Host "Next: copy the zip (or the folder) to another Windows 10+ PC, extract, then run ""Micalys Live Control.bat""."
