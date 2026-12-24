; live-control.iss — Inno Setup script: compiles the portable folder
; that build-windows.ps1 produces (dist\Micalys-LiveControl-win64) into
; dist\Micalys-LiveControl-Setup-<version>.exe. CI runs this with the
; Inno Setup preinstalled on the CI runner; locally it works with any Inno 6+:
;
;   ISCC.exe /DAppVersion=1.1.0 build-windows\live-control.iss
;
; Design notes:
;   - The payload is UNCHANGED from the portable zip: same folder, same
;     "Micalys Live Control.bat" launcher (the app needs its env vars —
;     never ship a shortcut to live-control.exe directly).
;   - AppId below is the upgrade identity — NEVER change it, or Windows
;     treats future versions as a different app instead of an update.
;   - User data (INPUT, logs) lives in %APPDATA%\MicalysLiveControl and
;     survives uninstalls — the launcher seeds it from {app} on first run.
;   - Paths are relative to THIS file's folder (build-windows\).

#define AppName "Micalys Live Control"
#ifndef AppVersion
#define AppVersion "dev"
#endif

[Setup]
AppId={{7C4A2F90-6B1E-4E3D-9A57-2C8E5D71B3F4}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher=GokulMedprime
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
UninstallDisplayName={#AppName}
OutputDir=..\dist
OutputBaseFilename=Micalys-LiveControl-Setup-{#AppVersion}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=admin
#if FileExists("..\dist\Micalys-LiveControl-win64\app.ico")
SetupIconFile=..\dist\Micalys-LiveControl-win64\app.ico
#endif

[Files]
Source: "..\dist\Micalys-LiveControl-win64\*"; DestDir: "{app}"; Flags: recursesubdirs createallsubdirs

[Tasks]
Name: "desktopicon"; Description: "Create a &desktop icon"; GroupDescription: "Additional icons:"

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\Micalys Live Control.bat"; WorkingDir: "{app}"; IconFilename: "{app}\app.ico"; Flags: runmaximized
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\Micalys Live Control.bat"; WorkingDir: "{app}"; IconFilename: "{app}\app.ico"; Tasks: desktopicon

[Run]
; Basler's USB camera driver ships inside the package — offer it at the
; end of setup (opt-in: it needs a replug and is only required for USB
; cameras; GigE needs no driver).
Filename: "msiexec.exe"; Parameters: "/i ""{app}\drivers\pylon_USB_Camera_Driver.msi"""; Description: "Install Basler USB camera driver (recommended for USB cameras)"; Flags: postinstall unchecked runasoriginaluser skipifdoesntexist
; Launch via the .bat, never the bare exe.
Filename: "{app}\Micalys Live Control.bat"; Description: "Launch {#AppName}"; WorkingDir: "{app}"; Flags: postinstall nowait unchecked skipifdoesntexist
