; Inno Setup script for AIDE (Universal Windows AMD64 + ARM64 Online Setup Wizard)
; Modeled on N1N4U/dcp deploy/dcp-setup.iss — single .exe download, no ports/tunnels.
#ifndef ReleaseTag
  #define ReleaseTag "stable"
#endif
#define AppName "AIDE"
#define AppVersion "0.2.0"
#define AppPublisher "N1N4U"
#define AppURL "https://github.com/N1N4U/AIDE"
#define AppExeName "aide.exe"
#define BaseDownloadURL "https://github.com/N1N4U/AIDE/releases/download/" + ReleaseTag
#define SumsURL BaseDownloadURL + "/SHA256SUMS.txt"

[Setup]
AppId={{8F6C2B4D-1A7E-4C3B-9D5E-2F4A6B8C0D12}
AppName={#AppName}
AppVerName={#AppName} {#AppVersion}
AppVersion={#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
DefaultDirName={autopf}\AIDE
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
ArchitecturesAllowed=x64compatible arm64
ArchitecturesInstallIn64BitMode=x64compatible arm64
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
CloseApplications=no
OutputDir=..\dist
OutputBaseFilename=aide-windows-setup
SetupIconFile=..\deploy\icon.ico
UninstallDisplayIcon={app}\icon.ico
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ChangesEnvironment=yes
UsePreviousTasks=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "addpath"; Description: "Add AIDE to user PATH"

[Files]
Source: "..\deploy\icon.ico"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\AIDE"; Filename: "{app}\{#AppExeName}"; IconFilename: "{app}\icon.ico"
Name: "{group}\Uninstall AIDE"; Filename: "{uninstallexe}"

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addpath; Check: NeedsAddPath('{app}')

[UninstallDelete]
Type: files; Name: "{autodesktop}\AIDE.lnk"

[Run]
; Silent updates have no Finish page.
Filename: "{app}\{#AppExeName}"; Flags: nowait skipifnotsilent; Check: CanLaunchAIDE

[Code]
const
  StartupKey = 'Software\Microsoft\Windows\CurrentVersion\Run';

var
  InstallSucceeded: Boolean;
  DesktopOption, StartupOption, LaunchOption: TNewCheckBox;

function CanLaunchAIDE(): Boolean;
begin
  Result := InstallSucceeded;
end;

function AddFinishOption(Caption: String; Row: Integer; Checked: Boolean): TNewCheckBox;
begin
  Result := TNewCheckBox.Create(WizardForm);
  Result.Parent := WizardForm.FinishedLabel.Parent;
  Result.Left := WizardForm.FinishedLabel.Left;
  Result.Top := WizardForm.FinishedLabel.Top + WizardForm.FinishedLabel.Height + ScaleY(12 + Row * 24);
  Result.Width := WizardForm.FinishedLabel.Width;
  Result.Height := ScaleY(22);
  Result.Caption := Caption;
  Result.Checked := Checked;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID <> wpFinished) or WizardSilent or not InstallSucceeded then
    exit;

  DesktopOption := AddFinishOption('Create a desktop shortcut', 0,
    FileExists(ExpandConstant('{autodesktop}\AIDE.lnk')));
  StartupOption := AddFinishOption('Start AIDE automatically when signing in to Windows', 1,
    RegValueExists(HKCU, StartupKey, 'AIDE'));
  LaunchOption := AddFinishOption('Open AIDE', 2, True);
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  ExePath, ShortcutPath, AppDir: String;
  ResultCode: Integer;
begin
  Result := True;
  if (CurPageID <> wpFinished) or WizardSilent or (LaunchOption = nil) then
    exit;

  ExePath := ExpandConstant('{app}\{#AppExeName}');
  AppDir := ExpandConstant('{app}');
  ShortcutPath := ExpandConstant('{autodesktop}\AIDE.lnk');
  if DesktopOption.Checked then
    CreateShellLink(ShortcutPath, 'AIDE', ExePath, '', AppDir,
      ExpandConstant('{app}\icon.ico'), 0, SW_SHOWNORMAL)
  else if FileExists(ShortcutPath) then
    DeleteFile(ShortcutPath);

  if StartupOption.Checked then
  begin
    if not RegWriteStringValue(HKCU, StartupKey, 'AIDE', '"' + ExePath + '"') then
      MsgBox('Could not enable AIDE startup at sign-in.', mbError, MB_OK);
  end
  else
    RegDeleteValue(HKCU, StartupKey, 'AIDE');

  if LaunchOption.Checked then
    if not ExecAsOriginalUser(ExePath, '', AppDir, SW_SHOWNORMAL, ewNoWait, ResultCode) then
      MsgBox('Could not open AIDE: ' + SysErrorMessage(ResultCode), mbError, MB_OK);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  // Cleanly stop any running AIDE process before replacing files so no lock popup appears.
  Exec(ExpandConstant('{cmd}'), '/C taskkill /F /IM aide.exe >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(400);
  Result := '';
end;

function GetTargetAsset(): String;
begin
  if IsARM64() then
    Result := 'aide-windows-arm64.exe'
  else
    Result := 'aide-windows-amd64.exe';
end;

function DownloadAndVerify(): String;
var
  ScriptPath: String;
  Script: TStringList;
  ResultCode: Integer;
  AppDir: String;
  ExePath: String;
  AssetName: String;
  DownloadURL: String;
  ScriptExePath: String;
begin
  AppDir := ExpandConstant('{app}');
  ExePath := AppDir + '\{#AppExeName}';
  ScriptExePath := ExePath;
  StringChangeEx(ScriptExePath, '''', '''''', True);
  AssetName := GetTargetAsset();
  DownloadURL := '{#BaseDownloadURL}/' + AssetName;
  ScriptPath := ExpandConstant('{tmp}\aide-download.ps1');

  Script := TStringList.Create;
  try
    Script.Add('$ErrorActionPreference = ''Stop''');
    Script.Add('[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12');
    Script.Add('$exe = ''' + ScriptExePath + '''');
    Script.Add('$staged = $exe + ''.download''');
    Script.Add('try {');
    Script.Add('Invoke-WebRequest -Uri ''' + DownloadURL + ''' -OutFile $staged -UseBasicParsing');
    Script.Add('$resp = Invoke-WebRequest -Uri ''{#SumsURL}'' -UseBasicParsing');
    Script.Add('if ($resp.Content -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($resp.Content) } else { $sums = [string]$resp.Content }');
    Script.Add('$line = ($sums -split "\r?\n" | Where-Object { $_ -match ''' + AssetName + ''' } | Select-Object -First 1)');
    Script.Add('if (-not $line) { throw ''Checksum entry not found for ' + AssetName + ''' }');
    Script.Add('$expected = ($line.Trim() -split ''\s+'')[0].ToLower()');
    Script.Add('$actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $staged).Hash.ToLower()');
    Script.Add('if ($actual -ne $expected) { throw "SHA-256 mismatch: expected $expected, got $actual" }');
    Script.Add('if ([IO.File]::Exists($exe)) { [IO.File]::Replace($staged, $exe, $null) } else { [IO.File]::Move($staged, $exe) }');
    Script.Add('} finally { Remove-Item -LiteralPath $staged -Force -ErrorAction SilentlyContinue }');
    Script.SaveToFile(ScriptPath);
  finally
    Script.Free;
  end;

  if not Exec('powershell.exe', '-NoProfile -ExecutionPolicy Bypass -File "' + ScriptPath + '"', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    Result := 'Failed to launch PowerShell to download ' + AssetName + '.';
    exit;
  end;
  if (ResultCode <> 0) or (not FileExists(ExePath)) then
  begin
    Result := 'Failed to download or verify ' + AssetName + ' (exit code ' + IntToStr(ResultCode) + '). Check your internet connection and try again.';
    exit;
  end;
  DeleteFile(ScriptPath);
  Result := '';
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ErrMsg: String;
begin
  if CurStep = ssPostInstall then
  begin
    ErrMsg := DownloadAndVerify();
    InstallSucceeded := ErrMsg = '';
    if not InstallSucceeded then
      MsgBox(ErrMsg, mbCriticalError, MB_OK);
  end;
end;

function NeedsAddPath(Param: String): Boolean;
var
  OrigPath: String;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then
  begin
    Result := True;
    exit;
  end;
  Result := Pos(';' + Param + ';', ';' + OrigPath + ';') = 0;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  ResultCode: Integer;
  Dlg: TSetupForm;
  Lbl: TNewStaticText;
  ChkData: TNewCheckBox;
  ChkCache: TNewCheckBox;
  BtnOk: TNewButton;
  BtnCancel: TNewButton;
begin
  if CurUninstallStep = usUninstall then
  begin
    RegDeleteValue(HKCU, StartupKey, 'AIDE');
    Exec(ExpandConstant('{cmd}'), '/C taskkill /F /IM aide.exe >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    if not UninstallSilent then
    begin
      Dlg := CreateCustomForm(ScaleX(380), ScaleY(185), False, True);
      try
        Dlg.Caption := 'AIDE Uninstall Options';
        Dlg.Position := poScreenCenter;

        Lbl := TNewStaticText.Create(Dlg);
        Lbl.Parent := Dlg;
        Lbl.Caption := 'Select any extra items you want to remove:';
        Lbl.Left := ScaleX(18);
        Lbl.Top := ScaleY(16);

        ChkData := TNewCheckBox.Create(Dlg);
        ChkData.Parent := Dlg;
        ChkData.Caption := 'Delete all AIDE data (settings.json, registry.db, global rules)';
        ChkData.Left := ScaleX(18);
        ChkData.Top := ScaleY(48);
        ChkData.Width := ScaleX(344);

        ChkCache := TNewCheckBox.Create(Dlg);
        ChkCache.Parent := Dlg;
        ChkCache.Caption := 'Delete local AIDE caches and logs (%LocalAppData%\AIDE)';
        ChkCache.Left := ScaleX(18);
        ChkCache.Top := ScaleY(78);
        ChkCache.Width := ScaleX(344);

        BtnOk := TNewButton.Create(Dlg);
        BtnOk.Parent := Dlg;
        BtnOk.Caption := 'Uninstall';
        BtnOk.ModalResult := mrOk;
        BtnOk.Default := True;
        BtnOk.Left := ScaleX(196);
        BtnOk.Top := ScaleY(128);
        BtnOk.Width := ScaleX(80);

        BtnCancel := TNewButton.Create(Dlg);
        BtnCancel.Parent := Dlg;
        BtnCancel.Caption := 'Skip';
        BtnCancel.ModalResult := mrCancel;
        BtnCancel.Cancel := True;
        BtnCancel.Left := ScaleX(284);
        BtnCancel.Top := ScaleY(128);
        BtnCancel.Width := ScaleX(80);

        if Dlg.ShowModal = mrOk then
        begin
          if ChkData.Checked then
            DelTree(ExpandConstant('{userappdata}\AIDE'), True, True, True);
          if ChkCache.Checked then
            DelTree(ExpandConstant('{localappdata}\AIDE'), True, True, True);
        end;
      finally
        Dlg.Free;
      end;
    end;
  end;
end;
