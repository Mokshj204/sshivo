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
AppName=SSHivo
AppVersion={#AppVersion}
AppVerName=SSHivo {#AppVersion}
AppPublisher=SSHivo
AppPublisherURL=https://github.com/Mokshj204/sshivo
VersionInfoVersion={#AppVersion}
DefaultDirName={autopf}\SSHivo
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

; The user's hosts, settings and vault in %AppData%\sshivo are kept on uninstall.
[Files]
Source: "{#Root}\build\bin\sshivo.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Root}\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "{#Root}\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; DestName: "THIRD_PARTY_NOTICES.txt"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\SSHivo"; Filename: "{app}\sshivo.exe"
Name: "{autodesktop}\SSHivo"; Filename: "{app}\sshivo.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\sshivo.exe"; Description: "{cm:LaunchProgram,SSHivo}"; Flags: nowait postinstall skipifsilent
; After "Restart to update" inside SSHivo.
Filename: "{app}\sshivo.exe"; Flags: nowait runasoriginaluser; Check: Relaunch

[Code]
function Param(const Name: String): Boolean;
begin
  Result := ExpandConstant('{param:' + Name + '|0}') = '1';
end;

function Relaunch: Boolean;
begin
  Result := WizardSilent and Param('RELAUNCH');
end;

function InUse(const FileName: String): Boolean;
var
  S: TFileStream;
begin
  Result := False;
  if FileExists(FileName) then
    try
      S := TFileStream.Create(FileName, fmOpenReadWrite or fmShareExclusive);
      S.Free;
    except
      Result := True;
    end;
end;

// SSHivo starts its own update while it is closing, so give it time to be gone.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  I: Integer;
begin
  Result := '';
  if not Param('UPDATE') then
    Exit;
  for I := 1 to 120 do
  begin
    if not InUse(ExpandConstant('{app}\sshivo.exe')) then
      Exit;
    Sleep(500);
  end;
  Result := 'SSHivo is still running.';
end;
