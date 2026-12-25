; The installer for Windows. First make the folder with go run ./tools/package, then run:
;   iscc /DVersion=0.1.0 tools\windows\musica.iss
; It installs for one person and needs no administrator.

#ifndef Version
  #define Version "0.0.0"
#endif
#define Folder "..\..\dist\musica-windows-amd64"

[Setup]
AppId={{5B0C6C1E-7C0A-4B7E-9D53-6E2B7C1F4A90}
AppName=Musica
AppVersion={#Version}
AppVerName=Musica {#Version}
AppPublisher=The Musica project
AppPublisherURL=https://github.com/NoobforAl/musica
AppSupportURL=https://github.com/NoobforAl/musica/issues
VersionInfoVersion={#Version}
DefaultDirName={autopf}\Musica
DefaultGroupName=Musica
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
LicenseFile=..\..\LICENSE
SetupIconFile=musica.ico
UninstallDisplayIcon={app}\musica.exe
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes
ChangesEnvironment=yes
ChangesAssociations=yes
OutputDir=..\..\dist
OutputBaseFilename=musica-windows-setup

[Tasks]
Name: path; Description: "Use the command musica in every terminal"
Name: files; Description: "Show .muse files with the Musica icon, and play them from their menu"

[InstallDelete]
; Files of an older version that a new one may not have.
Type: filesandordirs; Name: "{app}\licences"
Type: filesandordirs; Name: "{app}\verovio-data"
Type: filesandordirs; Name: "{app}\examples"
Type: files; Name: "{app}\*.dll"

[Files]
Source: "{#Folder}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs
Source: "..\..\examples\*"; DestDir: "{app}\examples"; Flags: ignoreversion recursesubdirs

[Icons]
Name: "{group}\Musica"; Filename: "{cmd}"; Parameters: "/k """"{app}\musica.exe"" help"""; WorkingDir: "{userdocs}"; IconFilename: "{app}\musica.exe"; Comment: "Open a terminal for Musica"
Name: "{group}\Musica Examples"; Filename: "{app}\examples"

[Registry]
Root: HKCU; Subkey: "Software\Classes\.muse"; ValueType: string; ValueData: "Musica.Music"; Flags: uninsdeletevalue; Tasks: files
Root: HKCU; Subkey: "Software\Classes\Musica.Music"; ValueType: string; ValueData: "Musica music"; Flags: uninsdeletekey; Tasks: files
Root: HKCU; Subkey: "Software\Classes\Musica.Music\DefaultIcon"; ValueType: string; ValueData: "{app}\musica.exe,0"; Tasks: files
Root: HKCU; Subkey: "Software\Classes\Musica.Music\shell"; ValueType: string; ValueData: "play"; Tasks: files
Root: HKCU; Subkey: "Software\Classes\Musica.Music\shell\play"; ValueType: string; ValueData: "Play with Musica"; Tasks: files
; The window stays open after a mistake, so that it can be read.
Root: HKCU; Subkey: "Software\Classes\Musica.Music\shell\play\command"; ValueType: string; ValueData: """{cmd}"" /c """"{app}\musica.exe"" play ""%1"" || pause"""; Tasks: files

[Run]
Filename: "https://github.com/NoobforAl/musica/blob/main/docs/tutorial.md"; Description: "Read how to begin"; Flags: postinstall shellexec nowait skipifsilent unchecked

[Code]
const
  EnvironmentKey = 'Environment';

// Gives the search path without the folder of Musica.
function PathWithout(Path, Folder: string): string;
var
  Part: string;
  I: Integer;
begin
  Result := '';
  while Path <> '' do
  begin
    I := Pos(';', Path);
    if I = 0 then
      I := Length(Path) + 1;
    Part := Copy(Path, 1, I - 1);
    Delete(Path, 1, I);
    if (Part <> '') and (CompareText(RemoveBackslash(Part), RemoveBackslash(Folder)) <> 0) then
    begin
      if Result <> '' then
        Result := Result + ';';
      Result := Result + Part;
    end;
  end;
end;

procedure SetPath(Add: Boolean);
var
  Old, New: string;
begin
  if not RegQueryStringValue(HKCU, EnvironmentKey, 'Path', Old) then
    Old := '';
  New := PathWithout(Old, ExpandConstant('{app}'));
  if Add then
  begin
    if New <> '' then
      New := New + ';';
    New := New + ExpandConstant('{app}');
  end;
  if New <> Old then
    RegWriteExpandStringValue(HKCU, EnvironmentKey, 'Path', New);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    SetPath(WizardIsTaskSelected('path'));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    SetPath(False);
end;
