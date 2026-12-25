; The installer for Windows. First make the folder with go run ./tools/package, then run:
;   iscc /DVersion=0.1.0 tools\windows\musica.iss
; It first asks: for everyone on this computer, or only for me. Only the first needs an
; administrator. Without questions: /ALLUSERS or /CURRENTUSER.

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
PrivilegesRequiredOverridesAllowed=dialog commandline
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

[Types]
Name: "full"; Description: "Everything (recommended)"
Name: "custom"; Description: "Choose the parts"; Flags: iscustom

[Components]
Name: "main"; Description: "Musica: checks music, and saves MIDI and MusicXML"; Types: full custom; Flags: fixed
Name: "engine"; Description: "Audio engine: plays music and saves it as sound"; Types: full
Name: "score"; Description: "Sheet music: draws pages to read and print"; Types: full
Name: "listen"; Description: "Recordings: finds the notes in a sound file"; Types: full
Name: "examples"; Description: "Examples"; Types: full

[Tasks]
Name: path; Description: "Use the command musica in every terminal"
Name: files; Description: "Show .muse files with the Musica icon, and play them with a double click"; Components: engine

[InstallDelete]
; Files of an older version that a new one may not have.
Type: filesandordirs; Name: "{app}\licences"
Type: filesandordirs; Name: "{app}\verovio-data"
Type: files; Name: "{app}\*.dll"
Type: files; Name: "{app}\*.onnx"
Type: files; Name: "{app}\musica*.exe"
Type: files; Name: "{app}\verovio.exe"

[Files]
; A file that no other line names belongs to the main part, so that nothing can be forgotten.
Source: "{#Folder}\*"; DestDir: "{app}"; Excludes: "\musica-engine.exe,\musica-plugin-host.exe,\musica-listen.exe,\verovio.exe,\verovio-data,\av*.dll,\sw*.dll,\onnxruntime.dll,\basic-pitch.onnx"; Flags: ignoreversion recursesubdirs; Components: main
Source: "{#Folder}\musica-engine.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: engine
Source: "{#Folder}\musica-plugin-host.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: engine
Source: "{#Folder}\av*.dll"; DestDir: "{app}"; Flags: ignoreversion; Components: engine listen
Source: "{#Folder}\sw*.dll"; DestDir: "{app}"; Flags: ignoreversion; Components: engine listen
Source: "{#Folder}\verovio.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: score
Source: "{#Folder}\verovio-data\*"; DestDir: "{app}\verovio-data"; Flags: ignoreversion recursesubdirs; Components: score
Source: "{#Folder}\musica-listen.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: listen
Source: "{#Folder}\onnxruntime.dll"; DestDir: "{app}"; Flags: ignoreversion; Components: listen
Source: "{#Folder}\basic-pitch.onnx"; DestDir: "{app}"; Flags: ignoreversion; Components: listen
; People change these pieces. So each version has its own folder, and nothing is written over.
Source: "..\..\examples\*"; DestDir: "{app}\examples\{#Version}"; Flags: onlyifdoesntexist recursesubdirs; Components: examples

[Icons]
Name: "{group}\Musica"; Filename: "{cmd}"; Parameters: "/k """"{app}\musica.exe"" help"""; WorkingDir: "%USERPROFILE%"; IconFilename: "{app}\musica.exe"; Comment: "Open a terminal for Musica"
Name: "{group}\Musica Examples"; Filename: "{app}\examples"; Comment: "Copy a piece to your own folder before you change it"; Components: examples

[Registry]
Root: HKA; Subkey: "Software\Classes\.muse"; ValueType: string; ValueData: "Musica.Music"; Flags: uninsdeletevalue; Tasks: files
Root: HKA; Subkey: "Software\Classes\Musica.Music"; ValueType: string; ValueData: "Musica music"; Flags: uninsdeletekey; Tasks: files
Root: HKA; Subkey: "Software\Classes\Musica.Music\DefaultIcon"; ValueType: string; ValueData: "{app}\musica.exe,0"; Tasks: files
Root: HKA; Subkey: "Software\Classes\Musica.Music\shell"; ValueType: string; ValueData: "play"; Tasks: files
Root: HKA; Subkey: "Software\Classes\Musica.Music\shell\play"; ValueType: string; ValueData: "Play with Musica"; Tasks: files
; The window stays open after a mistake, so that it can be read.
Root: HKA; Subkey: "Software\Classes\Musica.Music\shell\play\command"; ValueType: string; ValueData: """{cmd}"" /c """"{app}\musica.exe"" play ""%1"" || pause"""; Tasks: files

[Run]
Filename: "https://github.com/NoobforAl/musica/blob/main/docs/tutorial.md"; Description: "Read how to begin"; Flags: postinstall shellexec nowait skipifsilent unchecked

[Code]
// The search path of everyone, or of this person.
function EnvironmentKey: string;
begin
  if IsAdminInstallMode then
    Result := 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment'
  else
    Result := 'Environment';
end;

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
  if not RegQueryStringValue(HKA, EnvironmentKey, 'Path', Old) then
    Old := '';
  New := PathWithout(Old, ExpandConstant('{app}'));
  if Add then
  begin
    if New <> '' then
      New := New + ';';
    New := New + ExpandConstant('{app}');
  end;
  if New <> Old then
    RegWriteExpandStringValue(HKA, EnvironmentKey, 'Path', New);
end;

// The library that finds notes needs a part of Windows that most computers have, but not all.
procedure OfferRuntime;
var
  Code: Integer;
begin
  if SuppressibleMsgBox('Musica is installed. To read recordings, this computer also needs the Visual C++ Runtime from Microsoft. '
    + 'Everything else works without it.'#13#10#13#10'Download it from Microsoft now?', mbConfirmation, MB_YESNO, IDNO) = IDYES then
    ShellExec('open', 'https://aka.ms/vs/17/release/vc_redist.x64.exe', '', '', SW_SHOWNORMAL, ewNoWait, Code);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    SetPath(WizardIsTaskSelected('path'));
    if WizardIsComponentSelected('listen') and not FileExists(ExpandConstant('{sys}\msvcp140_1.dll')) then
      OfferRuntime;
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    SetPath(False);
end;
