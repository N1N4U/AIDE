; Inno Setup script for AIDE (Windows AMD64 Online Setup Wizard)
#ifndef ReleaseTag
  #define ReleaseTag "dev"
#endif
#define AppName "AIDE"
#define AppVersion "0.1.0"
#define AppPublisher "N1N4U"
#define AppURL "https://github.com/N1N4U/AIDE"
#define AppExeName "aide.exe"
#define DownloadURL "https://github.com/N1N4U/AIDE/releases/download/" + ReleaseTag + "/aide-windows-amd64.exe"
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
Name: "{group}\AIDE"; Filename: "{app}\{#AppExeName}"
Name: "{group}\Uninstall AIDE"; Filename: "{uninstallexe}"
Name: "{autodesktop}\AIDE"; Filename: "{app}\{#AppExeName}"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addpath; Check: NeedsAddPath('{app}')

[Run]
Filename: "powershell"; Parameters: "-NoProfile -ExecutionPolicy Bypass -Command ""$ErrorActionPreference='Stop'; New-Item -ItemType Directory -Force '{app}' | Out-Null; $exe = Join-Path '{app}' '{#AppExeName}'; Invoke-WebRequest -Uri '{#DownloadURL}' -OutFile $exe -UseBasicParsing; $sums = (Invoke-WebRequest -Uri '{#SumsURL}' -UseBasicParsing).Content; $line = ($sums -split ""`n"" | Where-Object {{ $_ -match 'aide-windows-amd64\.exe' }} | Select-Object -First 1); if ($line) {{ $expected = ($line.Trim() -split '\s+')[0].ToLower(); $actual = (Get-FileHash -Algorithm SHA256 -Path $exe).Hash.ToLower(); if ($actual -ne $expected) {{ Remove-Item $exe -Force; throw 'SHA-256 verification failed for aide-windows-amd64.exe' }} }}"""; Flags: runhidden waituntilterminated

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{cmd}'), '/C taskkill /F /IM aide.exe >nul 2>&1', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(300);
  Result := '';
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
