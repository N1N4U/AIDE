package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/N1N4U/AIDE/internal/proc"
)

var updateLock sync.Mutex

const (
	StableManifestURL = "https://github.com/N1N4U/AIDE/releases/latest/download/latest.json"
	DevManifestURL    = "https://github.com/N1N4U/AIDE/releases/download/dev/latest.json"
)

// AssetInfo describes a single downloadable asset in latest.json.
type AssetInfo struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// Manifest matches the N1N4U/dcp latest.json schema.
type Manifest struct {
	Version   string               `json:"version"`
	Tag       string               `json:"tag"`
	PubDate   string               `json:"pub_date"`
	Notes     string               `json:"notes"`
	Platforms map[string]AssetInfo `json:"platforms"`
}

// CheckResult reports whether an update is available for the current OS/arch.
type CheckResult struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	Tag             string `json:"tag"`
	PubDate         string `json:"pub_date,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
	PlatformKey     string `json:"platform_key"`
	DownloadURL     string `json:"download_url,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	Notes           string `json:"notes,omitempty"`
}

// PlatformKey returns the latest.json platform key for the running machine.
func PlatformKey() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x86_64"
	}
	return runtime.GOOS + "-" + arch
}

// FetchManifest downloads and parses latest.json from GitHub Releases.
func FetchManifest(channel string) (Manifest, error) {
	url := StableManifestURL
	if channel == "dev" {
		url = DevManifestURL
	}
	// Bypass GitHub CDN caching on rolling release manifests.
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	url = fmt.Sprintf("%s%st=%d", url, sep, time.Now().UnixMilli())
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return Manifest{}, err
	}
	req.Header.Set("User-Agent", "aide-updater/0.2")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return Manifest{}, fmt.Errorf("failed to reach GitHub latest.json: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Manifest{}, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	var m Manifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Check queries GitHub Releases latest.json for the selected channel ("stable" or "dev").
// Treats identical version OR identical short commit SHA suffix as up to date (matching dcp).
func Check(currentVersion, buildSHA, channel string) (CheckResult, error) {
	m, err := FetchManifest(channel)
	if err != nil {
		return CheckResult{}, err
	}
	pk := PlatformKey()
	sameSHA := buildSHA != "" && strings.HasSuffix(m.Version, buildSHA)
	res := CheckResult{
		CurrentVersion:  currentVersion,
		LatestVersion:   m.Version,
		Tag:             m.Tag,
		PubDate:         m.PubDate,
		UpdateAvailable: m.Version != "" && m.Version != currentVersion && !sameSHA,
		PlatformKey:     pk,
		Notes:           m.Notes,
	}
	if asset, ok := m.Platforms[pk]; ok {
		res.DownloadURL = asset.URL
		res.SHA256 = asset.SHA256
	}
	return res, nil
}

// DownloadAndVerify downloads an asset, verifies its SHA-256 checksum, and writes it to dest.
func DownloadAndVerify(asset AssetInfo, dest string) (string, error) {
	if asset.URL == "" {
		return "", errors.New("asset URL is empty")
	}
	expected := strings.ToLower(strings.TrimSpace(asset.SHA256))
	if decoded, err := hex.DecodeString(expected); err != nil || len(decoded) != sha256.Size {
		return "", errors.New("update manifest has no valid SHA-256 checksum")
	}
	client := &http.Client{Timeout: 180 * time.Second}
	req, err := http.NewRequest(http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "aide-updater/0.2")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return "", fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, actual)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(dest, data, 0o755); err != nil {
		return "", err
	}
	return actual, nil
}

// ApplyAndRelaunch downloads & verifies the latest binary, spawns a detached helper
// that waits for this PID to exit, swaps the executable in place, and auto-opens the new AIDE.
func ApplyAndRelaunch(currentVersion, buildSHA, channel string) (CheckResult, error) {
	if !updateLock.TryLock() {
		return CheckResult{}, errors.New("an update is already running")
	}
	restarting := false
	defer func() {
		if !restarting {
			updateLock.Unlock()
		}
	}()
	res, err := Check(currentVersion, buildSHA, channel)
	if err != nil {
		return res, err
	}
	if !res.UpdateAvailable {
		return res, nil
	}
	if res.DownloadURL == "" {
		return res, fmt.Errorf("no asset found for platform %s", res.PlatformKey)
	}
	exePath, err := os.Executable()
	if err != nil {
		return res, fmt.Errorf("resolve executable path: %w", err)
	}
	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		return res, err
	}

	tmpNew := filepath.Join(filepath.Dir(exePath), fmt.Sprintf(".aide-update-%d.exe", time.Now().UnixNano()))
	if _, err := DownloadAndVerify(AssetInfo{URL: res.DownloadURL, SHA256: res.SHA256}, tmpNew); err != nil {
		_ = os.Remove(tmpNew)
		return res, err
	}

	if runtime.GOOS == "windows" {
		scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("aide-apply-update-%d.ps1", time.Now().UnixNano()))
		pid := os.Getpid()
		ps := fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
$pidToWait = %d
$src = '%s'
$dst = '%s'
$backup = $dst + '.previous'
$log = Join-Path $env:TEMP 'aide-update-error.log'
for ($i = 0; $i -lt 40; $i++) {
  if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }
  Start-Sleep -Milliseconds 150
}
try {
  for ($i = 0; $i -lt 20; $i++) {
    try {
      [IO.File]::Replace($src, $dst, $backup)
      break
    } catch {
      if ($i -eq 19) { throw }
      Start-Sleep -Milliseconds 200
    }
  }
  try {
    Start-Process -FilePath $dst -ErrorAction Stop
  } catch {
    [IO.File]::Replace($backup, $dst, $null)
    throw
  }
  Remove-Item -LiteralPath $backup,$log -Force -ErrorAction SilentlyContinue
} catch {
  $_ | Out-String | Set-Content -LiteralPath $log
  Add-Type -AssemblyName System.Windows.Forms
  [void][Windows.Forms.MessageBox]::Show("AIDE could not install or launch the update. Details: $log", "AIDE Update")
} finally {
  Remove-Item -Force -LiteralPath $src,$PSCommandPath -ErrorAction SilentlyContinue
}
`, pid, escapePS(tmpNew), escapePS(exePath))
		if err := os.WriteFile(scriptPath, []byte(ps), 0o644); err != nil {
			_ = os.Remove(tmpNew)
			return res, err
		}
		cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
		proc.HideWindow(cmd)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(tmpNew)
			_ = os.Remove(scriptPath)
			return res, err
		}
		restarting = true
		go func() {
			time.Sleep(250 * time.Millisecond)
			os.Exit(0)
		}()
		return res, nil
	}

	if err := os.Rename(tmpNew, exePath); err != nil {
		return res, err
	}
	cmd := exec.Command(exePath)
	if err := cmd.Start(); err != nil {
		return res, err
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		os.Exit(0)
	}()
	return res, nil
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}
