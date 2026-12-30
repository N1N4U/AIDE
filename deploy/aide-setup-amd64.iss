; Inno Setup script for AIDE (Windows AMD64 Online Setup Wizard)
#ifndef ReleaseTag
  #define ReleaseTag "dev"
#endif
#define AppName "AIDE"
#define AppVersion "0.1.0"
#define AppPublisher "N1N4U"
#define AppURL "https://github.com/N1N4U/AIDE"
#define AppExeName "aide.exe"
#define AssetName "aide-windows-amd64.exe"
#define DownloadURL "https://github.com/N1N4U/AIDE/releases/download/" + ReleaseTag + "/" + AssetName
#define SumsURL "https://github.com/N1N4U/AIDE/releases/download/" + ReleaseTag + "/SHA256SUMS.txt"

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
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
CloseApplications=no
OutputDir=..\dist
OutputBaseFilename=aide-windows-amd64-setup
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ChangesEnvironment=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "addpath"; Description: "Add AIDE to user PATH"; Flags: checkedonce
Name: "desktopicon"; Description: "Create a desktop shortcut"; Flags: unchecked

[Icons]
Name: "{group}\AIDE"; Filename: "{cmd}"; Parameters: "/K """"{app}\{#AppExeName}"" help"""; WorkingDir: "{app}"
Name: "{group}\Uninstall AIDE"; Filename: "{uninstallexe}"
Name: "{autodesktop}\AIDE"; Filename: "{cmd}"; Parameters: "/K """"{app}\{#AppExeName}"" help"""; WorkingDir: "{app}"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addpath; Check: NeedsAddPath('{app}')

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{cmd}'), '/C taskkill /F /IM aide.exe >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(300);
  Result := '';
end;

function DownloadAndVerify(): String;
var
  ScriptPath: String;
  Script: TStringList;
  ResultCode: Integer;
  AppDir: String;
  ExePath: String;
begin
  AppDir := ExpandConstant('{app}');
  ExePath := AppDir + '\{#AppExeName}';
  ScriptPath := ExpandConstant('{tmp}\aide-download.ps1');

  Script := TStringList.Create;
  try
    Script.Add('$ErrorActionPreference = ''Stop''');
    Script.Add('[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12');
    Script.Add('New-Item -ItemType Directory -Force -Path ''' + AppDir + ''' | Out-Null');
    Script.Add('$exe = ''' + ExePath + '''');
    Script.Add('Invoke-WebRequest -Uri ''{#DownloadURL}'' -OutFile $exe -UseBasicParsing');
    Script.Add('$resp = Invoke-WebRequest -Uri ''{#SumsURL}'' -UseBasicParsing');
    Script.Add('if ($resp.Content -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($resp.Content) } else { $sums = [string]$resp.Content }');
    Script.Add('$line = ($sums -split "\r?\n" | Where-Object { $_ -match ''{#AssetName}'' } | Select-Object -First 1)');
    Script.Add('if (-not $line) { throw ''Checksum entry not found for {#AssetName}'' }');
    Script.Add('$expected = ($line.Trim() -split ''\s+'')[0].ToLower()');
    Script.Add('$actual = (Get-FileHash -Algorithm SHA256 -Path $exe).Hash.ToLower()');
    Script.Add('if ($actual -ne $expected) { Remove-Item $exe -Force -ErrorAction SilentlyContinue; throw "SHA-256 mismatch: expected $expected, got $actual" }');
    Script.SaveToFile(ScriptPath);
  finally
    Script.Free;
  end;

  if not Exec('powershell.exe', '-NoProfile -ExecutionPolicy Bypass -File "' + ScriptPath + '"', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    Result := 'Failed to launch PowerShell to download AIDE.';
    exit;
  end;
  if (ResultCode <> 0) or (not FileExists(ExePath)) then
  begin
    Result := 'Failed to download or verify {#AssetName} (exit code ' + IntToStr(ResultCode) + '). Check your internet connection and try again.';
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
    if ErrMsg <> '' then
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
  BtnOk: TNewButton;
  BtnCancel: TNewButton;
begin
  if CurUninstallStep = usUninstall then
  begin
    Exec(ExpandConstant('{cmd}'), '/C taskkill /F /IM aide.exe >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    if not UninstallSilent then
    begin
      Dlg := CreateCustomForm(ScaleX(380), ScaleY(160), False, True);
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
        ChkData.Caption := 'Delete global AIDE data (registry.db, global rules, config)';
        ChkData.Left := ScaleX(18);
        ChkData.Top := ScaleY(48);
        ChkData.Width := ScaleX(340);

        BtnOk := TNewButton.Create(Dlg);
        BtnOk.Parent := Dlg;
        BtnOk.Caption := 'Uninstall';
        BtnOk.ModalResult := mrOk;
        BtnOk.Default := True;
        BtnOk.Left := ScaleX(196);
        BtnOk.Top := ScaleY(102);
        BtnOk.Width := ScaleX(80);

        BtnCancel := TNewButton.Create(Dlg);
        BtnCancel.Parent := Dlg;
        BtnCancel.Caption := 'Keep';
        BtnCancel.ModalResult := mrCancel;
        BtnCancel.Cancel := True;
        BtnCancel.Left := ScaleX(284);
        BtnCancel.Top := ScaleY(102);
        BtnCancel.Width := ScaleX(80);

        if (Dlg.ShowModal = mrOk) and ChkData.Checked then
        begin
          DelTree(ExpandConstant('{userappdata}\AIDE'), True, True, True);
          DelTree(ExpandConstant('{localappdata}\AIDE'), True, True, True);
        end;
      finally
        Dlg.Free;
      end;
    end;
  end;
end;
