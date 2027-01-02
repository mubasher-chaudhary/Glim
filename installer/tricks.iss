; Tricks Windows installer (Inno Setup 6).
;
; Per-user install to %LOCALAPPDATA%\Programs\Tricks, no admin needed.
; Adds {app} to the user PATH (removed again on uninstall).
;
; Go handling: tricks run compiles programs with Go, so the installer
; checks whether Go is already installed (on the PATH, in Program
; Files, in %LOCALAPPDATA%\Programs\Go, or bundled from a previous
; Tricks install) and leaves it alone if so. Only when Go is missing
; does it download the official Go zip from go.dev and extract it to
; {app}\go. Uninstall removes {app}\go but never a system Go.
;
; Build: ISCC /DMyAppVersion=0.0.1 installer\tricks.iss
; Expects dist\tricks.exe to exist already (the release workflow
; builds it first). Output: dist\tricks-setup-<version>-windows-amd64.exe

#ifndef MyAppVersion
  #define MyAppVersion "0.0.1"
#endif

#define MyAppName "Tricks"
#define MyAppPublisher "Mubashir"
#define MyAppURL "https://github.com/mubasher-chaudhary/Tricks"
#define GoVersion "1.24.2"
#define GoZipName "go" + GoVersion + ".windows-amd64.zip"
#define GoDownloadUrl "https://go.dev/dl/" + GoZipName

[Setup]
AppId={{38A370ED-50DA-474A-B263-41E8182CEE3A}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}/issues
AppUpdatesURL={#MyAppURL}/releases
AppContact={#MyAppURL}/issues
AppComments=Write it like you say it. Simple English in, fast native programs out.
AppReadmeFile={#MyAppURL}#readme
LicenseFile=..\LICENSE
SetupIconFile=..\assets\tricks.ico
WizardImageFile=..\assets\wizard.bmp
WizardSmallImageFile=..\assets\wizard-small.bmp
VersionInfoVersion={#MyAppVersion}.0
VersionInfoProductName={#MyAppName}
VersionInfoProductVersion={#MyAppVersion}.0
VersionInfoCompany={#MyAppPublisher}
VersionInfoDescription=Tricks installer - Write it like you say it.
VersionInfoCopyright=Copyright (c) {#MyAppPublisher}
DefaultDirName={localappdata}\Programs\Tricks
DefaultGroupName=Tricks
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
OutputDir=..\dist
OutputBaseFilename=tricks-setup-{#MyAppVersion}-windows-amd64
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ChangesEnvironment=yes
UninstallDisplayName={#MyAppName} {#MyAppVersion}
UninstallDisplayIcon={app}\tricks.ico
SetupLogging=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Files]
Source: "..\dist\tricks.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\tricks.exe"; DestDir: "{app}"; DestName: "tiki.exe"; Flags: ignoreversion
Source: "..\libs\*"; DestDir: "{app}\libs"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\components\*"; DestDir: "{app}\components"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\examples\hello.trx"; DestDir: "{app}\examples"; Flags: ignoreversion
Source: "..\assets\tricks.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\assets\icon-dark.png"; DestDir: "{app}"; Flags: ignoreversion

[UninstallDelete]
; The Go copy this installer downloaded (if any). A pre-existing
; system Go lives outside {app} and is never touched.
Type: filesandordirs; Name: "{app}\go"
Type: dirifempty; Name: "{app}\examples"
Type: dirifempty; Name: "{app}"

[Code]
var
  DownloadPage: TDownloadWizardPage;
  GoDownloaded: Boolean;

{ ---------- user PATH helpers ---------- }

function NormalizePathEntry(Entry: String): String;
begin
  Result := Trim(Entry);
  while (Length(Result) > 1) and (Result[Length(Result)] = '\') do
    Delete(Result, Length(Result), 1);
end;

function PathContainsEntry(PathValue, Entry: String): Boolean;
var
  Rest, Part: String;
  SemicolonPos: Integer;
begin
  Result := False;
  Rest := PathValue;
  while Rest <> '' do
  begin
    SemicolonPos := Pos(';', Rest);
    if SemicolonPos = 0 then
    begin
      Part := Rest;
      Rest := '';
    end
    else
    begin
      Part := Copy(Rest, 1, SemicolonPos - 1);
      Delete(Rest, 1, SemicolonPos);
    end;
    if CompareText(NormalizePathEntry(Part), NormalizePathEntry(Entry)) = 0 then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function GetUserPath: String;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', Result) then
    Result := '';
end;

procedure AddToUserPath(Entry: String);
var
  PathValue: String;
begin
  PathValue := GetUserPath;
  if PathContainsEntry(PathValue, Entry) then
  begin
    Log('PATH already contains ' + Entry);
    Exit;
  end;
  if (PathValue <> '') and (PathValue[Length(PathValue)] <> ';') then
    PathValue := PathValue + ';';
  PathValue := PathValue + Entry;
  if RegWriteExpandStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', PathValue) then
    Log('Added ' + Entry + ' to the user PATH')
  else
    Log('WARNING: could not add ' + Entry + ' to the user PATH');
end;

procedure RemoveFromUserPath(Entry: String);
var
  PathValue, Rest, Part, NewPath: String;
  SemicolonPos: Integer;
begin
  PathValue := GetUserPath;
  if not PathContainsEntry(PathValue, Entry) then
    Exit;
  NewPath := '';
  Rest := PathValue;
  while Rest <> '' do
  begin
    SemicolonPos := Pos(';', Rest);
    if SemicolonPos = 0 then
    begin
      Part := Rest;
      Rest := '';
    end
    else
    begin
      Part := Copy(Rest, 1, SemicolonPos - 1);
      Delete(Rest, 1, SemicolonPos);
    end;
    if CompareText(NormalizePathEntry(Part), NormalizePathEntry(Entry)) <> 0 then
    begin
      if NewPath <> '' then
        NewPath := NewPath + ';';
      NewPath := NewPath + Part;
    end;
  end;
  if RegWriteExpandStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', NewPath) then
    Log('Removed ' + Entry + ' from the user PATH');
end;

{ ---------- Go detection ---------- }

function GoInstalled: Boolean;
var
  ResultCode: Integer;
begin
  Result :=
    FileExists(ExpandConstant('{app}\go\bin\go.exe')) or
    FileExists(ExpandConstant('{pf}\Go\bin\go.exe')) or
    FileExists(ExpandConstant('{localappdata}\Programs\Go\bin\go.exe'));
  if Result then
    Exit;
  { Anything else on the PATH counts too. }
  if Exec(ExpandConstant('{cmd}'), '/C where go.exe >nul 2>nul', '',
       SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Result := (ResultCode = 0);
end;

{ ---------- Go download + extract ---------- }

function OnDownloadProgress(const Url, FileName: String;
  const Progress, ProgressMax: Int64): Boolean;
begin
  if Progress = ProgressMax then
    Log('Downloaded ' + FileName);
  Result := True;
end;

procedure InitializeWizard;
begin
  DownloadPage := CreateDownloadPage(
    SetupMessage(msgWizardPreparing),
    SetupMessage(msgPreparingDesc),
    @OnDownloadProgress);
  GoDownloaded := False;
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID <> wpReady then
    Exit;
  if GoInstalled then
  begin
    Log('Go is already installed; skipping the Go download.');
    Exit;
  end;
  if GoDownloaded and FileExists(ExpandConstant('{tmp}\{#GoZipName}')) then
    Exit; { already downloaded on an earlier pass through this page }

  Log('Go not found; downloading {#GoDownloadUrl}');
  DownloadPage.Clear;
  DownloadPage.Add('{#GoDownloadUrl}', '{#GoZipName}', '');
  DownloadPage.Show;
  try
    try
      DownloadPage.Download;
      GoDownloaded := True;
    except
      if DownloadPage.AbortedByUser then
        Log('Go download aborted by user.')
      else
        MsgBox('Tricks needs Go to compile your programs, and the Go download failed.' + #13#10 + #13#10 +
          'Check your internet connection and run Tricks setup again, or install Go yourself from https://go.dev/dl/ and then run Tricks setup again.' + #13#10 + #13#10 +
          'Setup will now stop; nothing was installed.',
          mbError, MB_OK);
      Result := False;
    end;
  finally
    DownloadPage.Hide;
  end;
end;

procedure ExtractDownloadedGo;
var
  ZipPath, Command: String;
  ResultCode: Integer;
begin
  ZipPath := ExpandConstant('{tmp}\{#GoZipName}');
  WizardForm.StatusLabel.Caption := 'Installing Go (this can take a minute)...';
  WizardForm.ProgressGauge.Style := npbstMarquee;
  try
    { The official zip contains a top-level go folder, so extracting
      into the app folder lands the compiler at go\bin\go.exe inside it. }
    Command := '-NoProfile -ExecutionPolicy Bypass -Command "Expand-Archive -LiteralPath ''' +
      ZipPath + ''' -DestinationPath ''' + ExpandConstant('{app}') + ''' -Force"';
    if not Exec(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
         Command, '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
      ResultCode := -1;
  finally
    WizardForm.ProgressGauge.Style := npbstNormal;
  end;
  if (ResultCode <> 0) or (not FileExists(ExpandConstant('{app}\go\bin\go.exe'))) then
    RaiseException('Tricks was installed, but Go could not be extracted, so "tricks run" will not work yet.' + #13#10 + #13#10 +
      'Fix: install Go yourself from https://go.dev/dl/, or run Tricks setup again.');
  DeleteFile(ZipPath);
  Log('Go installed to ' + ExpandConstant('{app}\go'));
end;

{ ---------- install / uninstall steps ---------- }

procedure WarmUpBuildCache;
var
  ResultCode: Integer;
begin
  { Warm Tricks's Go build cache once, so the user's first `tricks run`
    does not pay the cold-cache compile cost. Failure is harmless:
    the first real run would simply compile then instead. }
  WizardForm.StatusLabel.Caption := 'Warming up Tricks (first compile)...';
  if Exec(ExpandConstant('{app}\tricks.exe'),
       'run "' + ExpandConstant('{app}\examples\hello.trx') + '"',
       '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Log('Warm-up run finished with code ' + IntToStr(ResultCode))
  else
    Log('Warm-up run could not start; skipping');
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    AddToUserPath(ExpandConstant('{app}'));
    if GoDownloaded then
      ExtractDownloadedGo
    else if not GoInstalled then
      { Reached only in silent installs, where the download page
        never runs. Fail loudly instead of leaving a broken Tricks. }
      RaiseException('Tricks needs Go to compile your programs, but Go was not found and could not be downloaded in this install mode.' + #13#10 + #13#10 +
        'Fix: install Go from https://go.dev/dl/, or run Tricks setup again without silent mode.');
    WarmUpBuildCache;
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  CacheDir: String;
begin
  if CurUninstallStep = usUninstall then
  begin
    { Offer to remove the compiled-program cache too. The cache
      lives under the user profile, outside the app folder, so
      uninstall would otherwise leave it behind. Silent
      uninstalls keep it, so scripted removal loses nothing. }
    CacheDir := ExpandConstant('{localappdata}\Tricks');
    if DirExists(CacheDir) and (not UninstallSilent) then
    begin
      if MsgBox('Also remove Tricks''s cache folder?' + #13#10 + CacheDir + #13#10 + #13#10 +
           'It only holds compiled programs and can be rebuilt. Your own .trx files are not in there.',
           mbConfirmation, MB_YESNO) = IDYES then
        DelTree(CacheDir, True, True, True);
    end;
  end;
  if CurUninstallStep = usPostUninstall then
    RemoveFromUserPath(ExpandConstant('{app}'));
end;
