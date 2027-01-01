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
CloseApplications=yes
CloseApplicationsFilter=aide.exe
RestartApplications=no
OutputDir=..\dist
OutputBaseFilename=aide-windows-setup
SetupIconFile=icon.ico
WizardSmallImageFile=icon.png
SetupLogging=yes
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
Source: "icon.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "{tmp}\aide.exe"; DestDir: "{app}"; DestName: "{#AppExeName}"; ExternalSize: 20000000; Flags: external ignoreversion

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
  DownloadPage: TDownloadWizardPage;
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

procedure InitializeWizard;
begin
  DownloadPage := CreateDownloadPage('Downloading AIDE',
    'Setup will verify the download before installing it.', nil);
  DownloadPage.ShowBaseNameInsteadOfUrl := True;
end;

function GetTargetAsset(): String;
begin
  if IsARM64() then
    Result := 'aide-windows-arm64.exe'
  else
    Result := 'aide-windows-amd64.exe';
end;

function GetAssetChecksum(const AssetName: String): String;
var
  Lines: TArrayOfString;
  I, J: Integer;
  Line, Name: String;
begin
  if not LoadStringsFromFile(ExpandConstant('{tmp}\SHA256SUMS.txt'), Lines) then
    RaiseException('Could not read the release checksum list.');

  for I := 0 to GetArrayLength(Lines) - 1 do
  begin
    Line := Trim(Lines[I]);
    if Length(Line) <= 64 then
      continue;
    if (Line[65] <> ' ') and (Line[65] <> #9) then
      continue;
    Name := Trim(Copy(Line, 66, Length(Line)));
    if Copy(Name, 1, 1) = '*' then
      Delete(Name, 1, 1);
    if Name <> AssetName then
      continue;

    Result := Lowercase(Copy(Line, 1, 64));
    for J := 1 to Length(Result) do
      if Pos(Result[J], '0123456789abcdef') = 0 then
        RaiseException('Invalid SHA-256 checksum for ' + AssetName + '.');
    exit;
  end;
  RaiseException('No SHA-256 checksum was published for ' + AssetName + '.');
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  AssetName, Expected: String;
begin
  Result := '';
  AssetName := GetTargetAsset();
  DownloadPage.Show;
  try
    try
      DownloadPage.Clear;
      DownloadPage.Add('{#SumsURL}', 'SHA256SUMS.txt', '');
      DownloadPage.Download;
      Expected := GetAssetChecksum(AssetName);

      DownloadPage.Clear;
      DownloadPage.Add('{#BaseDownloadURL}/' + AssetName, 'aide.exe', Expected);
      DownloadPage.Download;
    except
      if DownloadPage.AbortedByUser then
        Result := 'AIDE download was canceled.'
      else
        Result := 'Could not prepare ' + AssetName + ' for installation: ' + GetExceptionMessage;
      Log(Result);
    end;
  finally
    DownloadPage.Hide;
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    InstallSucceeded := FileExists(ExpandConstant('{app}\{#AppExeName}'));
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
