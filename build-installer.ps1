# Build an installable Windows setup EXE (Inno Setup) for non-technical users.
#
# Prerequisites:
#   1. Inno Setup 6 installed. This script looks for ISCC.exe in common paths.
#   2. Run build-windows.ps1 first OR let this script run it (recommended).
#
# Usage:
#   .\build-installer.ps1
# Optional:
#   .\build-installer.ps1 -SkipBuild   (use existing dist\Micalys-LiveControl-win64)
#   .\build-installer.ps1 -ISCC "C:\Program Files (x86)\Inno Setup 6\ISCC.exe"

param(
    [switch]$SkipBuild,
    [string]$ISCC
)

$ErrorActionPreference = "Stop"

function Write-Step([string]$msg) {
    Write-Host ""
    Write-Host "=== $msg ===" -ForegroundColor Cyan
}

function Fail([string]$msg) {
    Write-Host "FAIL: $msg" -ForegroundColor Red
    exit 1
}

$repo = $PSScriptRoot
Set-Location $repo

if (-not $SkipBuild) {
    Write-Step "Step 1: build portable payload (build-windows.ps1)"
    $bw = Join-Path $repo "build-windows.ps1"
    if (-not (Test-Path $bw)) { Fail "build-windows.ps1 not found in $repo" }
    & powershell -NoProfile -ExecutionPolicy Bypass -File $bw
    if ($LASTEXITCODE -ne 0) { Fail "build-windows.ps1 failed." }
} else {
    Write-Step "Step 1: skipped build (using existing dist\Micalys-LiveControl-win64)"
}

$payload = Join-Path $repo "dist\Micalys-LiveControl-win64"
if (-not (Test-Path $payload)) {
    Fail "Portable folder not found: $payload. Run without -SkipBuild."
}

# Make sure the machine-specific calibration file is in the payload before packaging.
Write-Step "Step 1b: copy INPUT\data_move.json into payload"
$dataMoveSrc = Join-Path $repo "INPUT\data_move.json"
$dataMoveDstDir = Join-Path $payload "INPUT"
if (-not (Test-Path $dataMoveDstDir)) {
    New-Item -ItemType Directory -Path $dataMoveDstDir | Out-Null
}
if (Test-Path $dataMoveSrc) {
    Copy-Item $dataMoveSrc (Join-Path $dataMoveDstDir "data_move.json") -Force
    Write-Host "Copied INPUT\data_move.json -> $dataMoveDstDir\data_move.json"
} else {
    Fail "INPUT\data_move.json not found at $dataMoveSrc"
}

Write-Step "Step 2: find Inno Setup compiler (ISCC.exe)"
if ([string]::IsNullOrWhiteSpace($ISCC)) {
    $candidates = @(
        "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
        "C:\Program Files\Inno Setup 6\ISCC.exe",
        "C:\Program Files (x86)\Inno Setup 7\ISCC.exe",
        "C:\Program Files\Inno Setup 7\ISCC.exe"
    )
    foreach ($c in $candidates) {
        if (Test-Path $c) { $ISCC = $c; break }
    }
    if ([string]::IsNullOrWhiteSpace($ISCC)) {
        $cmd = Get-Command ISCC.exe -ErrorAction SilentlyContinue
        if ($cmd) { $ISCC = $cmd.Source }
    }
}
if ([string]::IsNullOrWhiteSpace($ISCC) -or -not (Test-Path $ISCC)) {
    Fail "ISCC.exe not found. Install Inno Setup 6/7, or pass -ISCC ""C:\path\to\ISCC.exe""."
}
Write-Host "Using ISCC: $ISCC"

Write-Step "Step 3: compile installer (installer.iss)"
$iss = Join-Path $repo "installer.iss"
if (-not (Test-Path $iss)) { Fail "installer.iss not found in $repo" }

& $ISCC $iss
if ($LASTEXITCODE -ne 0) { Fail "Inno Setup compilation failed (ISCC exit code $LASTEXITCODE)." }

$setupExe = Join-Path $repo "dist\MicalysLiveControl-Setup.exe"
if (-not (Test-Path $setupExe)) {
    # Inno might use a different name; try to find any *Setup*.exe in dist
    $found = Get-ChildItem (Join-Path $repo "dist") -Filter "*Setup*.exe" -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($found) { $setupExe = $found.FullName }
}
if (Test-Path $setupExe) {
    $mb = [math]::Round((Get-Item $setupExe).Length / 1MB, 1)
    Write-Step "Done"
    Write-Host "Installer created: $setupExe ($mb MB)"
    Write-Host "Send this .exe to the doctor. They run it, click Next/Install, then launch from Start Menu."
} else {
    Write-Host "Build finished but no Setup.exe found in dist\. Check Inno Setup output above." -ForegroundColor Yellow
}
