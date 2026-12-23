# Make a 256x256 app.ico from the repo logo. Inno Setup needs a real
# .ico for the installer icon and shortcuts; the repo only ships a PNG.
# Produces a single-image "PNG-in-ICO" (supported since Vista) into the
# portable payload, so the installer can reference {app}\app.ico.
#
# Usage:  .\build-windows\png-to-ico.ps1 [-Png web\images\logo512.png]
# Run AFTER build-windows.ps1 (the payload folder must exist).

param(
    [string]$Png = "web\images\logo512.png",
    [string]$OutIco = "dist\Micalys-LiveControl-win64\app.ico"
)

$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Drawing

if (-not (Test-Path $Png)) { Write-Host "FAIL: $Png not found" -ForegroundColor Red; exit 1 }
$outDir = Split-Path -Parent $OutIco
if ($outDir -and -not (Test-Path $outDir)) {
    Write-Host "FAIL: $outDir does not exist — run build-windows.ps1 first" -ForegroundColor Red
    exit 1
}

$src = [System.Drawing.Image]::FromFile((Resolve-Path $Png).Path)
$bmp = New-Object System.Drawing.Bitmap 256, 256
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
$g.DrawImage($src, 0, 0, 256, 256)
$g.Dispose(); $src.Dispose()

$ms = New-Object System.IO.MemoryStream
$bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
$bmp.Dispose()
$pngBytes = $ms.ToArray()

# ICO container: 6-byte ICONDIR + 16-byte ICONDIRENTRY, then the PNG.
# Width/height 256 is encoded as byte 0 (256 doesn't fit a byte).
$bytes = New-Object System.Collections.Generic.List[byte]
$bytes.AddRange([BitConverter]::GetBytes([UInt16]0))                    # reserved
$bytes.AddRange([BitConverter]::GetBytes([UInt16]1))                    # type: icon
$bytes.AddRange([BitConverter]::GetBytes([UInt16]1))                    # image count
$bytes.Add(0)                                                           # width 256
$bytes.Add(0)                                                           # height 256
$bytes.Add(0)                                                           # palette size
$bytes.Add(0)                                                           # reserved
$bytes.AddRange([BitConverter]::GetBytes([UInt16]1))                    # color planes
$bytes.AddRange([BitConverter]::GetBytes([UInt16]32))                   # bits per pixel
$bytes.AddRange([BitConverter]::GetBytes([UInt32]$pngBytes.Length))    # data size
$bytes.AddRange([BitConverter]::GetBytes([UInt32]22))                   # data offset
$bytes.AddRange($pngBytes)

[System.IO.File]::WriteAllBytes((Join-Path (Get-Location) $OutIco), $bytes.ToArray())
Write-Host "created: $OutIco (256x256, $($(Get-Item $OutIco).Length) bytes)"
