@echo off
rem Build the portable Windows app (folder + zip). See build-windows.ps1 for steps.
set "SCRIPT_DIR=%~dp0"
powershell -NoProfile -ExecutionPolicy Bypass -File "%SCRIPT_DIR%build-windows.ps1" %*
if errorlevel 1 (
  echo.
  echo Build failed.
  pause
  exit /b 1
)
echo.
echo Done. Output is in the "dist" folder next to this script.
pause
