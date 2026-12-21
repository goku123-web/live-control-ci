; Inno Setup script for Micalys Live Control
; Build by running build-installer.ps1 (it compiles this file with ISCC).
;
; Output: dist\MicalysLiveControl-Setup.exe (one file you can send to the doctor)

#define MyAppName "Micalys Live Control"
#define MyAppVersion "1.0.0"
#define MyAppPublisher "Micalys"
#define MyAppExeName "live-control.exe"
; Launcher .bat is what users should run (sets env like INPUT_FOLDER). We also allow launching the exe, but shortcut points to the .bat.
#define MyAppLauncherName "Micalys Live Control.bat"

[Setup]
AppId={{8E3A9F2C-6B4D-4A1E-9C7F-2D5E8A1B3C4F}}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\Micalys Live Control
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
; One-file setup that extracts and installs
OutputDir=dist
OutputBaseFilename=MicalysLiveControl-Setup
Compression=lzma2
SolidCompression=yes
; Allow non-admin install? Usually better per-machine in Program Files requires admin; default is admin for {autopf}.
PrivilegesRequired=admin
UninstallDisplayIcon={app}\live-control.exe
; Show language selection? Keep simple: English only.
; Architectures: 64-bit Windows
ArchitecturesInstallIn64BitMode=x64compatible

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
; Copy everything from the portable payload folder built by build-windows.ps1
Source: "dist\Micalys-LiveControl-win64\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppLauncherName}"; WorkingDir: "{app}"
Name: "{group}\Uninstall {#MyAppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppLauncherName}"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
; After install, offer to launch the app
Filename: "{app}\{#MyAppLauncherName}"; Description: "Launch {#MyAppName}"; Flags: nowait postinstall skipifsilent

[Messages]
; Optional: you can customize messages later if needed.
