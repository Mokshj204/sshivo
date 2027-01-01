; Inno Setup script for the Windows installer. From the project root, after `wails build`:
;   ISCC.exe /DAppVersion=0.1.0 build\windows\sshivo.iss
; The installer is written to dist\.
#ifndef AppVersion
  #error Pass the version, for example /DAppVersion=0.1.0
#endif
#define Root "..\.."

[Setup]
; Never change AppId: it is how an update finds the installed copy.
AppId={{6F0B8C52-3D1E-4B7A-9C64-5A2E7D90B1F3}
AppName=Sshivo
AppVersion={#AppVersion}
AppVerName=Sshivo {#AppVersion}
AppPublisher=Sshivo
AppPublisherURL=https://github.com/Mokshj204/sshivo
VersionInfoVersion={#AppVersion}
DefaultDirName={autopf}\Sshivo
DisableProgramGroupPage=yes
; Installs for the current user without admin rights; the user can pick all users.
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog commandline
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
LicenseFile={#Root}\LICENSE
SetupIconFile=icon.ico
UninstallDisplayIcon={app}\sshivo.exe
WizardStyle=modern
Compression=lzma2
SolidCompression=yes
OutputDir={#Root}\dist
OutputBaseFilename=sshivo-v{#AppVersion}-windows-amd64-setup

[Tasks]
Name: desktopicon; Description: "{cm:CreateDesktopIcon}"; Flags: unchecked

[Files]
Source: "{#Root}\build\bin\sshivo.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Root}\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "{#Root}\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; DestName: "THIRD_PARTY_NOTICES.txt"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Sshivo"; Filename: "{app}\sshivo.exe"
Name: "{autodesktop}\Sshivo"; Filename: "{app}\sshivo.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\sshivo.exe"; Description: "{cm:LaunchProgram,Sshivo}"; Flags: nowait postinstall skipifsilent

; The user's hosts, settings and vault in %AppData%\sshivo are kept on uninstall.
