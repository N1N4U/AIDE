package updater

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"time"
)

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
	UpdateAvailable bool   `json:"update_available"`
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

// Check queries GitHub Releases latest.json for the selected channel ("stable" or "dev").
func Check(currentVersion, channel string) (CheckResult, error) {
	url := StableManifestURL
	if channel == "dev" {
		url = DevManifestURL
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return CheckResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CheckResult{}, fmt.Errorf("updater returned HTTP %d", resp.StatusCode)
	}
	var m Manifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{
		CurrentVersion:  currentVersion,
		LatestVersion:   m.Version,
		Tag:             m.Tag,
		UpdateAvailable: m.Version != "" && m.Version != currentVersion,
		Notes:           m.Notes,
	}
	if asset, ok := m.Platforms[PlatformKey()]; ok {
		res.DownloadURL = asset.URL
		res.SHA256 = asset.SHA256
	}
	return res, nil
}
