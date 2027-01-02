package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/providers"
)

type catalogCacheFile struct {
	UpdatedAt string                       `json:"updated_at"`
	Catalogs  map[string]providers.Catalog `json:"catalogs"`
}

var (
	catalogMu        sync.RWMutex
	catalogMem       = map[string]providers.Catalog{}
	catalogUpdatedAt string
	catalogLoaded    bool
	prefetchOnce     sync.Once
	lastProbeAt      string
)

func catalogCachePath() (string, error) {
	dir, err := codespace.GlobalDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "catalog-cache.json"), nil
}

func ensureCatalogDiskLoaded() {
	catalogMu.Lock()
	defer catalogMu.Unlock()
	if catalogLoaded {
		return
	}
	catalogLoaded = true
	p, err := catalogCachePath()
	if err != nil {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var file catalogCacheFile
	if json.Unmarshal(data, &file) == nil && file.Catalogs != nil {
		catalogMem = file.Catalogs
		catalogUpdatedAt = file.UpdatedAt
	}
}

func saveCatalogDisk(updatedAt string, snapshot map[string]providers.Catalog) {
	p, err := catalogCachePath()
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if data, err := json.MarshalIndent(catalogCacheFile{UpdatedAt: updatedAt, Catalogs: snapshot}, "", "  "); err == nil {
		_ = os.WriteFile(p, append(data, '\n'), 0o600)
	}
}

// StartCatalogPrefetch spawns a one-shot background goroutine on app startup that
// fetches model catalogs for all installed providers concurrently, stores them in
// memory and catalog-cache.json, and exits cleanly once finished.
func (s *Service) StartCatalogPrefetch() {
	prefetchOnce.Do(func() {
		ensureCatalogDiskLoaded()
		go func() {
			s.refreshAllCatalogsSync()
		}()
	})
}

// StartInstanceCatalogPrefetch spawns a one-shot background goroutine to fetch
// and cache the model catalog for a single provider instance/account (e.g. when
// a new account is added or its profile/env settings change), then exits cleanly.
func (s *Service) StartInstanceCatalogPrefetch(id string) {
	go func() {
		ensureCatalogDiskLoaded()
		inst, ok := providers.GetInstance(id)
		if !ok {
			return
		}
		cat, err := providers.DiscoverModelsForInstance(inst)
		if err != nil || len(cat.Models) == 0 {
			return
		}
		now := time.Now().UTC().Format(time.RFC3339)
		catalogMu.Lock()
		catalogMem[inst.ID] = cat
		catalogUpdatedAt = now
		lastProbeAt = now
		snapshot := make(map[string]providers.Catalog, len(catalogMem))
		for k, v := range catalogMem {
			snapshot[k] = v
		}
		catalogMu.Unlock()
		saveCatalogDisk(now, snapshot)
	}()
}

func (s *Service) refreshAllCatalogsSync() map[string]providers.Catalog {
	ensureCatalogDiskLoaded()
	detectedMap := map[string]providers.Info{}
	for _, info := range providers.DetectAll() {
		detectedMap[info.ID] = info
	}
	instances, _ := providers.LoadInstances()
	if len(instances) == 0 {
		instances = providers.DefaultInstances()
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := map[string]providers.Catalog{}

	for _, inst := range instances {
		info := detectedMap[inst.Driver]
		hasOverride := inst.BinaryPath != ""
		if !info.Installed && !hasOverride && inst.Driver != "claude" && inst.Driver != "gemini" {
			continue
		}
		wg.Add(1)
		go func(target providers.Instance) {
			defer wg.Done()
			cat, err := providers.DiscoverModelsForInstance(target)
			if err != nil || len(cat.Models) == 0 {
				return
			}
			mu.Lock()
			results[target.ID] = cat
			mu.Unlock()
		}(inst)
	}
	wg.Wait()

	now := time.Now().UTC().Format(time.RFC3339)
	catalogMu.Lock()
	for k, v := range results {
		catalogMem[k] = v
	}
	catalogUpdatedAt = now
	snapshot := make(map[string]providers.Catalog, len(catalogMem))
	for k, v := range catalogMem {
		snapshot[k] = v
	}
	lastProbeAt = now
	catalogMu.Unlock()

	saveCatalogDisk(now, snapshot)
	return snapshot
}

// CachedCatalogsResponse returns pre-fetched model catalogs without blocking on CLIs.
type CachedCatalogsResponse struct {
	UpdatedAt string                       `json:"updated_at"`
	Catalogs  map[string]providers.Catalog `json:"catalogs"`
}

func (s *Service) GetCachedCatalogs() CachedCatalogsResponse {
	ensureCatalogDiskLoaded()
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	out := make(map[string]providers.Catalog, len(catalogMem))
	for k, v := range catalogMem {
		out[k] = v
	}
	return CachedCatalogsResponse{
		UpdatedAt: catalogUpdatedAt,
		Catalogs:  out,
	}
}

func (s *Service) RefreshAllCatalogs() CachedCatalogsResponse {
	snap := s.refreshAllCatalogsSync()
	catalogMu.RLock()
	updated := catalogUpdatedAt
	catalogMu.RUnlock()
	return CachedCatalogsResponse{
		UpdatedAt: updated,
		Catalogs:  snap,
	}
}

// ProviderInstancesResponse bundles all configured instances + probe timestamp.
type ProviderInstancesResponse struct {
	Instances   []providers.InstanceView `json:"instances"`
	CheckedAt   string                   `json:"checked_at"`
	Environment string                   `json:"environment"`
}

func (s *Service) ListProviderInstances() (ProviderInstancesResponse, error) {
	ensureCatalogDiskLoaded()
	instances, err := providers.LoadInstances()
	if err != nil {
		return ProviderInstancesResponse{}, err
	}
	detectedMap := map[string]providers.Info{}
	for _, info := range providers.DetectAll() {
		detectedMap[info.ID] = info
	}
	catalogMu.RLock()
	cats := make(map[string]providers.Catalog, len(catalogMem))
	for k, v := range catalogMem {
		cats[k] = v
	}
	checkedAt := lastProbeAt
	catalogMu.RUnlock()
	if checkedAt == "" {
		checkedAt = time.Now().UTC().Format(time.RFC3339)
		catalogMu.Lock()
		lastProbeAt = checkedAt
		catalogMu.Unlock()
	}

	views := make([]providers.InstanceView, 0, len(instances))
	for _, inst := range instances {
		info := detectedMap[inst.Driver]
		_, isDef := providers.DriverInfo(inst.ID)
		v := providers.InstanceView{
			Instance:            inst,
			Binary:              info.Binary,
			Protocol:            info.Protocol,
			Installed:           info.Installed,
			ResolvedPath:        info.Path,
			Version:             info.Version,
			SupportsResume:      info.SupportsResume,
			SupportsApprovals:   info.SupportsApprovals,
			SupportsCatalog:     info.SupportsCatalog,
			SupportsEffort:      info.SupportsEffort,
			SupportsPermissions: info.SupportsPermissions,
			IsDefault:           isDef,
		}
		if inst.BinaryPath != "" {
			if _, statErr := os.Stat(inst.BinaryPath); statErr == nil {
				v.Installed = true
				v.ResolvedPath = inst.BinaryPath
			}
		}
		if cat, ok := cats[inst.ID]; ok {
			v.ModelCount = len(cat.Models)
			v.Account = cat.Account
		} else if cat, ok := cats[inst.Driver]; ok {
			v.ModelCount = len(cat.Models)
			v.Account = cat.Account
		}
		views = append(views, v)
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "Local"
	}
	return ProviderInstancesResponse{
		Instances:   views,
		CheckedAt:   checkedAt,
		Environment: host,
	}, nil
}

func (s *Service) SaveProviderInstance(inst providers.Instance) (providers.Instance, error) {
	prev, hadPrev := providers.GetInstance(inst.ID)
	saved, err := providers.UpsertInstance(inst)
	if err != nil {
		return saved, err
	}
	if !hadPrev || prev.HomeDir != saved.HomeDir || prev.BinaryPath != saved.BinaryPath || prev.ServerURL != saved.ServerURL || prev.ServerPassword != saved.ServerPassword || len(prev.Env) != len(saved.Env) || (!prev.Enabled && saved.Enabled) {
		s.StartInstanceCatalogPrefetch(saved.ID)
	}
	return saved, nil
}

func (s *Service) AddProviderInstance(driver, displayName string) (providers.Instance, error) {
	created, err := providers.AddInstance(driver, displayName)
	if err != nil {
		return created, err
	}
	// Spawn a background goroutine to prefetch this new account's model catalog immediately.
	s.StartInstanceCatalogPrefetch(created.ID)
	return created, nil
}

func (s *Service) DeleteProviderInstance(id string) error {
	return providers.DeleteInstance(id)
}

// GetUsageLimits fetches real-time rate limit windows for enabled providers.
func (s *Service) GetUsageLimits() []providers.ProviderUsage {
	return providers.FetchAllUsage()
}
