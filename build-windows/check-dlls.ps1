# Drift check for the Windows package — twin of the baseline-libs.txt
# check in build-linux/build-deb-docker.sh. The bundled DLL set must
# match the recorded baseline; any toolchain/pylon/OpenCV change shows
# up here as a different set, even when the app still builds and runs.
#
# Usage:  .\build-windows\check-dlls.ps1 [-Payload dist\Micalys-LiveControl-win64]
# First run records the baseline; every later run verifies against it.
param([string]$Payload = "dist\Micalys-LiveControl-win64")

$ErrorActionPreference = "Stop"
$baseline = Join-Path $PSScriptRoot "baseline-dlls.txt"
$current  = "dist\dll-list.txt"

if (-not (Test-Path $Payload)) {
    Write-Host "FAIL: $Payload not found — build first (build-windows.ps1)" -ForegroundColor Red
    exit 1
}

$root = (Resolve-Path $Payload).Path
Get-ChildItem $Payload -Recurse -File |
    ForEach-Object { $_.FullName.Substring($root.Length).TrimStart('\') -replace '\\', '/' } |
    Where-Object { $_ -match '\.dll$' } |
    Sort-Object | Set-Content -Path $current -Encoding ascii

if (-not (Test-Path $baseline)) {
    Copy-Item $current $baseline
    Write-Host "baseline created: $baseline ($((Get-Content $baseline).Count) DLLs)"
    Write-Host "review it once, then never delete it — every future build is compared against this list."
    exit 0
}

$diff = Compare-Object (Get-Content $baseline) (Get-Content $current)
if ($diff) {
    Write-Host "FAIL: bundled DLL set drifted from the baseline:" -ForegroundColor Red
    $diff | ForEach-Object { "{0} {1}" -f $_.SideIndicator, $_.InputObject } | Write-Host
    Write-Host ""
    Write-Host "If the change is intentional (updated MSYS2/pylon/OpenCV):"
    Write-Host "    Copy-Item dist\dll-list.txt $baseline -Force"
    Write-Host "If not: something changed under you — compare versions before shipping."
    exit 1
}
Write-Host "no drift: $((Get-Content $baseline).Count) DLLs match the baseline"
