# Release, Installer & GitHub Actions CI/CD

> Modeled directly on [N1N4U/dcp](https://github.com/N1N4U/dcp) — adapted for **Wails v3 (Go)** and Windows AMD64 + ARM64 releases.

## 1. Repository & License

- **Repo:** `https://github.com/N1N4U/AIDE` (Public)
- **License:** **GPL-3.0** (`LICENSE` file in repo root)
- **Branch / Tag convention:**
  - Push to `main` → rolling `dev` pre-release (same pattern as `N1N4U/dcp`, ignoring `**.md`, `doc/**`, `LICENSE`, `.github/ISSUE_TEMPLATE/**`)
  - Push tag `v*` → versioned GitHub Release

## 2. Release Assets (Initial Windows Target)

Every release publishes:

1. `aide-windows-amd64.exe` — standalone portable binary (Windows x64)
2. `aide-windows-arm64.exe` — standalone portable binary (Windows ARM64)
3. `aide-windows-amd64-setup.exe` — online Inno Setup wizard (AMD64)
4. `aide-windows-arm64-setup.exe` — online Inno Setup wizard (ARM64)
5. `latest.json` — update manifest (matching `N1N4U/dcp` schema)
6. `SHA256SUMS.txt` — SHA-256 checksums for every asset

## 3. `latest.json` Schema (Matching `N1N4U/dcp`)

```json
{
  "version": "0.1.0",
  "tag": "v0.1.0",
  "pub_date": "2026-12-30T00:00:00Z",
  "notes": "## Recent Changes\n\n- ...",
  "platforms": {
    "windows-x86_64": {
      "url": "https://github.com/N1N4U/AIDE/releases/download/v0.1.0/aide-windows-amd64.exe",
      "sha256": "<hex>"
    },
    "windows-arm64": {
      "url": "https://github.com/N1N4U/AIDE/releases/download/v0.1.0/aide-windows-arm64.exe",
      "sha256": "<hex>"
    },
    "windows-x86_64-setup": {
      "url": "https://github.com/N1N4U/AIDE/releases/download/v0.1.0/aide-windows-amd64-setup.exe",
      "sha256": "<hex>"
    },
    "windows-arm64-setup": {
      "url": "https://github.com/N1N4U/AIDE/releases/download/v0.1.0/aide-windows-arm64-setup.exe",
      "sha256": "<hex>"
    }
  }
}
```

## 4. Inno Setup Online Installer (`deploy/aide-setup-*.iss`)

Following the exact design of `N1N4U/dcp`'s `deploy/dcp-setup.iss`:

- **Tiny installer:** Bundles only `icon.ico` + wizard logic; downloads the matching `aide-windows-<arch>.exe` directly from GitHub Releases during install (and verifies its SHA-256 against `latest.json` / `SHA256SUMS.txt`!).
- **Proper Windows app registration:**
  - Installs to `{autopf}\AIDE` (`PrivilegesRequired=lowest` with `dialog` override, no forced admin prompt)
  - Start Menu shortcut + optional Desktop shortcut
  - Optional **Add AIDE to user `PATH`** (`HKCU\Environment\Path` with duplicate guard)
  - Clean `PrepareToInstall` stops any running `aide.exe` before replacing
  - Proper **Add/Remove Programs** uninstaller (`{uninstallexe}`) with an optional checkbox dialog to wipe `%AppData%\AIDE` and `%LocalAppData%\AIDE` (unchecked by default so user settings/registry aren't lost on accident)
- **Architecture guards:**
  - AMD64 installer: `ArchitecturesAllowed=x64compatible`, `ArchitecturesInstallIn64BitMode=x64compatible`
  - ARM64 installer: `ArchitecturesAllowed=arm64`, `ArchitecturesInstallIn64BitMode=arm64`

## 5. GitHub Actions Workflow (`.github/workflows/release.yml`)

```text
Job 1: build-ui (ubuntu-latest)
  - Node 22, npm ci, npm run build in ui/
  - Upload ui-dist artifact

Job 2: build-windows-exe (windows-latest, matrix: amd64, arm64)
  - Download ui-dist
  - Setup Go (stable) + Wails v3 CLI
  - Cross-compile CGO_ENABLED=0 GOOS=windows GOARCH=<amd64|arm64>
    (pure Go + web-tree-sitter WASM keeps cross-builds fast and clean)
  - Output aide-windows-<arch>.exe + upload artifact

Job 3: build-windows-setup (windows-latest, matrix: amd64, arm64)
  - Install/locate Inno Setup 6 (ISCC.exe)
  - Compile deploy/aide-setup-<arch>.iss
  - Output aide-windows-<arch>-setup.exe + upload artifact

Job 4: publish-release (ubuntu-latest, needs: [build-windows-exe, build-windows-setup])
  - Download all artifacts into dist/
  - Generate SHA256SUMS.txt
  - Generate latest.json with version, tag, pub_date, commit notes, and sha256 per asset
  - Publish/update GitHub Release (rolling `dev` on main, tagged release on `v*`)
```

## 6. In-App Updater (`internal/updater`)

- Fetches `latest.json` from GitHub Releases (checks user-selected channel: `stable` or `dev`).
- Compares version against embedded build version/SHA.
- Downloads matching `aide-windows-<arch>.exe` (or launches setup.exe), verifies SHA-256 checksum, replaces binary safely, and restarts.
