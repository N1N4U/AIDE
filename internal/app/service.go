package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/N1N4U/AIDE/internal/lean"
	"github.com/N1N4U/AIDE/internal/proc"
	"github.com/N1N4U/AIDE/internal/providers"
	"github.com/N1N4U/AIDE/internal/router"
	"github.com/N1N4U/AIDE/internal/rules"
	"github.com/N1N4U/AIDE/internal/settings"
	"github.com/N1N4U/AIDE/internal/terminal"
	"github.com/N1N4U/AIDE/internal/updater"
	"github.com/N1N4U/AIDE/internal/worktree"
)

// Service exposes AIDE's Phase 1 + Phase 2 capabilities to the Wails v3 frontend.
type Service struct {
	terminals terminal.Manager
	version   string
	buildSHA  string
}

// NewService constructs the AIDE application service.
func NewService(version, buildSHA string) *Service {
	if version == "" {
		version = "0.2.0-dev"
	}
	return &Service{version: version, buildSHA: buildSHA}
}

// AppInfo describes runtime metadata for the UI header/settings.
type AppInfo struct {
	Version   string `json:"version"`
	GlobalDir string `json:"global_dir"`
	Platform  string `json:"platform"`
	GoArch    string `json:"goarch"`
}

func (s *Service) GetAppInfo() (AppInfo, error) {
	gd, err := codespace.GlobalDir()
	if err != nil {
		return AppInfo{}, err
	}
	return AppInfo{
		Version:   s.version,
		GlobalDir: gd,
		Platform:  updater.PlatformKey(),
		GoArch:    runtime.GOARCH,
	}, nil
}

func (s *Service) ListCodespaces() ([]codespace.Entry, error) {
	reg, err := codespace.OpenRegistry("")
	if err != nil {
		return nil, err
	}
	defer reg.Close()
	return reg.List()
}

func (s *Service) InitCodespace(dir, name string) (codespace.Meta, error) {
	reg, err := codespace.OpenRegistry("")
	if err != nil {
		return codespace.Meta{}, err
	}
	defer reg.Close()
	meta, err := codespace.Init(dir, name, reg)
	if err != nil {
		return meta, err
	}
	// Baseline files.json once on brand-new codespace so Checkpoint starts at (0).
	if _, statErr := os.Stat(filepath.Join(dir, codespace.AIDirName, "checkpoints", "files.json")); os.IsNotExist(statErr) {
		if _, err := contextgit.Checkpoint(dir, "initial baseline", nil); err != nil {
			return meta, fmt.Errorf("initial baseline checkpoint failed: %w", err)
		}
	}
	// Auto-index Context Git graph on first open if no nodes exist yet, and ensure snapshot.md exists.
	nodes, err := contextgit.ListNodes(dir)
	if err != nil {
		return meta, err
	}
	if len(nodes) == 0 {
		if _, err := contextgit.AutoIndex(dir); err != nil {
			return meta, fmt.Errorf("auto-index failed: %w", err)
		}
		nodes, err = contextgit.ListNodes(dir)
		if err != nil {
			return meta, err
		}
		if _, err := lean.WriteIndexAndNodes(dir, nodes); err != nil {
			return meta, err
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, codespace.AIDirName, "snapshot.md")); os.IsNotExist(statErr) {
		eff, err := rules.Load(dir)
		if err != nil {
			return meta, err
		}
		if _, err := lean.BuildSnapshot(dir, meta, eff.Body, "", nodes); err != nil {
			return meta, err
		}
	}
	return meta, ensureInitialThread(dir)
}

func (s *Service) RelocateCodespace(dir string) (codespace.Meta, error) {
	reg, err := codespace.OpenRegistry("")
	if err != nil {
		return codespace.Meta{}, err
	}
	defer reg.Close()
	return codespace.Relocate(dir, reg)
}

// StatusResponse aggregates codespace metadata, drift, node index, and rules summary.
type StatusResponse struct {
	Codespace codespace.Meta         `json:"codespace"`
	Drift     contextgit.DriftReport `json:"drift"`
	Nodes     []contextgit.Node      `json:"nodes"`
	IndexTOON string                 `json:"index_toon"`
	Rules     rules.EffectiveRules   `json:"rules"`
}

func (s *Service) GetStatus(dir string) (StatusResponse, error) {
	meta, err := codespace.ReadMeta(dir)
	if err != nil {
		return StatusResponse{}, err
	}
	_ = codespace.EnsureAgentsStub(dir, meta.Name)
	drift, err := contextgit.DetectDrift(dir)
	if err != nil {
		return StatusResponse{}, err
	}
	nodes, err := contextgit.ListNodes(dir)
	if err != nil {
		return StatusResponse{}, err
	}
	eff, err := rules.Load(dir)
	if err != nil {
		return StatusResponse{}, err
	}
	return StatusResponse{
		Codespace: meta,
		Drift:     drift,
		Nodes:     nodes,
		IndexTOON: lean.EncodeIndexTOON(nodes),
		Rules:     eff,
	}, nil
}

func (s *Service) SaveNode(dir, id string, files, deps []string, body string) (contextgit.Node, error) {
	n := contextgit.Node{
		NodeFrontmatter: contextgit.NodeFrontmatter{
			ID:             id,
			Status:         contextgit.NodeFresh,
			VerifiedGitSHA: contextgit.GitHEAD(dir),
			Files:          files,
			EdgesOut:       deps,
		},
		Body: body,
	}
	if err := contextgit.SaveNode(dir, n); err != nil {
		return contextgit.Node{}, err
	}
	nodes, _ := contextgit.ListNodes(dir)
	_, _ = lean.WriteIndexAndNodes(dir, nodes)
	return n, nil
}

func (s *Service) ListCommits(dir string) ([]contextgit.CommitRecord, error) {
	return contextgit.ListCommits(dir)
}

func (s *Service) Checkpoint(dir, message string, verifiedNodes []string) (contextgit.CommitRecord, error) {
	cp, err := contextgit.Checkpoint(dir, message, verifiedNodes)
	if err != nil {
		return contextgit.CommitRecord{}, err
	}
	nodes, _ := contextgit.ListNodes(dir)
	_, _ = lean.WriteIndexAndNodes(dir, nodes)
	if meta, merr := codespace.ReadMeta(dir); merr == nil {
		eff, _ := rules.Load(dir)
		_, _ = lean.BuildSnapshot(dir, meta, eff.Body, "", nodes)
	}
	return cp, nil
}

func (s *Service) BuildSnapshot(dir, stage string) (string, error) {
	meta, err := codespace.ReadMeta(dir)
	if err != nil {
		return "", err
	}
	nodes, err := contextgit.ListNodes(dir)
	if err != nil {
		return "", err
	}
	eff, err := rules.Load(dir)
	if err != nil {
		return "", err
	}
	return lean.BuildSnapshot(dir, meta, eff.Body, stage, nodes)
}

func (s *Service) ListThreads(dir string) ([]contextgit.ThreadMeta, error) {
	if err := ensureInitialThread(dir); err != nil {
		return nil, err
	}
	return contextgit.ListThreads(dir)
}

func (s *Service) CreateThread(dir, id, title string, activeNodes []string) (contextgit.ThreadMeta, error) {
	return contextgit.CreateThread(dir, id, title, activeNodes)
}

func (s *Service) BuildHandoff(dir, threadID, goal, stage, nextStep string, activeNodes []string) (string, error) {
	if !validThread.MatchString(threadID) {
		return "", errors.New("invalid thread ID")
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := threadIsAvailable(root, threadID); err != nil {
		return "", err
	}
	return router.BuildHandoff(dir, threadID, goal, stage, nextStep, activeNodes)
}

func (s *Service) LoadRules(dir string) (rules.EffectiveRules, error) {
	return rules.Load(dir)
}

func (s *Service) ReadCodespaceRulesRaw(dir string) (string, error) {
	p := filepath.Join(dir, codespace.AIDirName, "rules.md")
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return "---\nworkflow: standard-feature\nstrict: false\n---\n- Check .ai/index.toon before editing.\n", nil
	}
	return string(data), err
}

func (s *Service) SaveCodespaceRulesRaw(dir, content string) error {
	if err := codespace.EnsureLayout(dir); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, codespace.AIDirName, "rules.md"), []byte(content), 0o644)
}

func (s *Service) VerifyGate(dir, stage, summary string, changedFiles []string, exitCode *int, checkpointID string) (rules.GateResult, error) {
	eff, err := rules.Load(dir)
	if err != nil {
		return rules.GateResult{}, err
	}
	return rules.VerifyGate(eff, stage, rules.GateEvidence{
		Summary:      summary,
		ChangedFiles: changedFiles,
		ExitCode:     exitCode,
		CheckpointID: checkpointID,
	}), nil
}

func (s *Service) DetectProviders() []providers.Info {
	return providers.DetectAll()
}

func (s *Service) LoadRoles(dir string) ([]router.RoleConfig, error) {
	return router.LoadRoles(dir)
}

func (s *Service) SaveRoles(dir string, roles []router.RoleConfig) error {
	return router.SaveRoles(dir, roles)
}

func (s *Service) RunProviderPrompt(dir, providerID, role, prompt string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, err := providers.RunPrompt(ctx, providerID, dir, role, prompt, nil)
	if err != nil {
		return out, err
	}
	// Deterministic backend auto-checkpoint after every provider turn.
	_, _ = contextgit.Checkpoint(dir, fmt.Sprintf("auto: %s/%s turn", providerID, role), nil)
	return out, nil
}

func (s *Service) ListWorktrees(dir string) ([]worktree.Info, error) {
	return worktree.List(dir)
}

func (s *Service) CreateWorktree(dir, threadID, branch string) (worktree.Info, error) {
	if !validThread.MatchString(threadID) {
		return worktree.Info{}, errors.New("invalid thread ID")
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return worktree.Info{}, err
	}
	defer root.Close()
	if err := threadIsAvailable(root, threadID); err != nil {
		return worktree.Info{}, err
	}
	if err := root.MkdirAll(".ai/cache/worktrees", 0755); err != nil {
		return worktree.Info{}, err
	}
	return worktree.Create(root.Name(), threadID, branch)
}

func (s *Service) CheckUpdate(channel string) (updater.CheckResult, error) {
	return updater.Check(s.version, s.buildSHA, channel)
}

// ApplyUpdate downloads & SHA-256 verifies the latest binary, replaces this exe, and auto-relaunches.
func (s *Service) ApplyUpdate(channel string) (updater.CheckResult, error) {
	return updater.ApplyAndRelaunch(s.version, s.buildSHA, channel)
}

// ListFiles returns up to 300 relative project files (skipping caches and node_modules).
func (s *Service) ListFiles(root string) ([]string, error) {
	ignore := map[string]bool{".git": true, "node_modules": true, "dist": true, "bin": true, "target": true}
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != root && ignore[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		if rel == "." {
			return nil
		}
		entry := filepath.ToSlash(rel)
		if d.IsDir() {
			entry += "/"
		}
		out = append(out, entry)
		if len(out) >= 300 {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

func registeredRoot(dir string) (*os.Root, error) {
	meta, err := codespace.ReadMeta(dir)
	if err != nil {
		return nil, err
	}
	registry, err := codespace.OpenRegistry("")
	if err != nil {
		return nil, err
	}
	defer registry.Close()
	entry, err := registry.GetByID(meta.ID)
	if err != nil {
		return nil, err
	}
	requested, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if requested != filepath.Clean(entry.Path) {
		return nil, errors.New("codespace path is not registered; relocate it first")
	}
	return os.OpenRoot(entry.Path)
}

func (s *Service) ReadFile(dir, relPath string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.Open(relPath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 512*1024+1))
	if err != nil {
		return "", err
	}
	if len(data) > 512*1024 {
		return "", errors.New("file exceeds 512 KB preview limit")
	}
	return string(data), nil
}

func (s *Service) WriteFile(dir, relPath, content string) error {
	root, err := registeredRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(relPath), 0755); err != nil {
		return err
	}
	return root.WriteFile(relPath, []byte(content), 0644)
}

// ShellResult captures the outcome of a terminal command executed inside a codespace.
type ShellResult struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	FTSRef   string `json:"fts_ref,omitempty"`
}

// RunShellCommand executes a command in dir (PowerShell on Windows, sh elsewhere)
// and indexes bulky output into .ai/cache/outputs.db (FTS5) for lean mode.
func (s *Service) RunShellCommand(dir, command string) (ShellResult, error) {
	if strings.TrimSpace(command) == "" {
		return ShellResult{}, errors.New("command is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Command", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	proc.HideWindow(cmd)
	if dir != "" {
		cmd.Dir = dir
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()

	exitCode := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		} else {
			return ShellResult{Command: command, ExitCode: -1, Output: err.Error()}, nil
		}
	}
	out := buf.String()
	res := ShellResult{Command: command, ExitCode: exitCode, Output: out}

	if dir != "" && len(out) > 2048 {
		if store, serr := lean.OpenOutputStore(dir); serr == nil {
			if sum, kerr := store.Store("terminal", exitCode, out, 30); kerr == nil {
				res.FTSRef = sum.Ref
			}
			_ = store.Close()
		}
	}
	return res, nil
}

// CreateEmptyFile creates a new file inside the codespace root if it does not exist.
func (s *Service) CreateEmptyFile(dir, relPath string) error {
	root, err := registeredRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(relPath), 0755); err != nil {
		return err
	}
	file, err := root.OpenFile(relPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	return file.Close()
}

// LoadSettings reads global %AppData%\AIDE\settings.json.
func (s *Service) LoadSettings() (settings.Settings, error) {
	return settings.Load()
}

// SaveSettings persists global %AppData%\AIDE\settings.json (layout sizes, mode, tabs).
func (s *Service) SaveSettings(cfg settings.Settings) (settings.Settings, error) {
	return settings.Save(cfg)
}

// RemoveCodespace removes the registration and leaves project files on disk.
func (s *Service) RemoveCodespace(id string) error {
	registry, err := codespace.OpenRegistry("")
	if err != nil {
		return err
	}
	defer registry.Close()
	return registry.Remove(id)
}
func (s *Service) CreateWorkspaceFolder(dir, name string) error {
	root, err := registeredRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Mkdir(name, 0755)
}
func (s *Service) UpdateAntigravity() error {
	if !turnLock.TryLock() {
		return errors.New("finish the active chat turn before updating Antigravity")
	}
	defer turnLock.Unlock()
	binary, err := exec.LookPath("agy")
	if err != nil {
		return errors.New("install the official Antigravity CLI and add agy to PATH first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "update")
	proc.HideWindow(cmd)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if len(detail) > 2000 {
			detail = detail[len(detail)-2000:]
		}
		return fmt.Errorf("Antigravity update: %w %s", err, detail)
	}
	return nil
}
func (s *Service) RenameWorkspaceEntry(dir, from, name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:") {
		return errors.New("enter a single file or folder name")
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	target := filepath.Join(filepath.Dir(from), name)
	if _, err := root.Lstat(target); err == nil {
		return errors.New("an entry with this name already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return root.Rename(from, target)
}

func (s *Service) DeleteWorkspaceEntry(dir, entry string) error {
	root, err := registeredRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(entry)
}

func safeResolve(dir, relPath string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	_ = root.Close()
	absRoot, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(filepath.Join(absRoot, relPath))
	if clean != absRoot && !strings.HasPrefix(strings.ToLower(clean), strings.ToLower(absRoot+string(filepath.Separator))) {
		return "", errors.New("path escapes codespace root")
	}
	return clean, nil
}

// RevealInExplorer opens the OS default file manager (e.g., RustFly, Explorer) at the target folder.
func (s *Service) RevealInExplorer(dir, relPath string) error {
	target, err := safeResolve(dir, relPath)
	if err != nil {
		return err
	}
	if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
		target = filepath.Dir(target)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// Using ShellExecute via `start ""` respects the user's default folder handler (e.g. RustFly).
		cmd = exec.Command("cmd.exe", "/C", "start", "", target)
		proc.HideWindow(cmd)
	case "darwin":
		cmd = exec.Command("open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	return cmd.Start()
}

// MoveWorkspaceEntry moves a file or folder into targetDirRel (drag-and-drop or Cut+Paste).
func (s *Service) MoveWorkspaceEntry(dir, srcRel, targetDirRel string) error {
	src, err := safeResolve(dir, srcRel)
	if err != nil {
		return err
	}
	dstDir, err := safeResolve(dir, targetDirRel)
	if err != nil {
		return err
	}
	if info, err := os.Stat(dstDir); err != nil || !info.IsDir() {
		return errors.New("destination is not a directory")
	}
	dst := filepath.Join(dstDir, filepath.Base(src))
	if strings.EqualFold(src, dst) {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(dst)+string(filepath.Separator), strings.ToLower(src)+string(filepath.Separator)) {
		return errors.New("cannot move a folder inside itself")
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("destination %q already exists", filepath.Base(src))
	}
	return os.Rename(src, dst)
}

// CopyWorkspaceEntry copies a file or folder into targetDirRel (Copy+Paste).
func (s *Service) CopyWorkspaceEntry(dir, srcRel, targetDirRel string) error {
	src, err := safeResolve(dir, srcRel)
	if err != nil {
		return err
	}
	dstDir, err := safeResolve(dir, targetDirRel)
	if err != nil {
		return err
	}
	base := filepath.Base(src)
	dst := filepath.Join(dstDir, base)
	if _, err := os.Stat(dst); err == nil {
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		for i := 1; i < 100; i++ {
			candidate := filepath.Join(dstDir, fmt.Sprintf("%s-copy-%d%s", stem, i, ext))
			if _, cerr := os.Stat(candidate); os.IsNotExist(cerr) {
				dst = candidate
				break
			}
		}
	}
	return copyRecursive(src, dst)
}

func copyRecursive(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, info.Mode())
	}
	if err := os.MkdirAll(dst, info.Mode()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyRecursive(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// CopyFileTree returns a printable tree of files/directories starting at startRel.
func (s *Service) CopyFileTree(dir, startRel string, dirsOnly bool) (string, error) {
	base, err := safeResolve(dir, startRel)
	if err != nil {
		return "", err
	}
	if info, statErr := os.Stat(base); statErr == nil && !info.IsDir() {
		base = filepath.Dir(base)
		startRel, _ = filepath.Rel(dir, base)
	}
	ignore := map[string]bool{".git": true, "node_modules": true, "dist": true, "bin": true, "target": true}
	var b strings.Builder
	var walk func(abs, prefix string) error
	walk = func(abs, prefix string) error {
		entries, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		filtered := make([]os.DirEntry, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() && ignore[e.Name()] {
				continue
			}
			if dirsOnly && !e.IsDir() {
				continue
			}
			filtered = append(filtered, e)
		}
		for i, e := range filtered {
			last := i == len(filtered)-1
			branch := "├── "
			nextPrefix := prefix + "│   "
			if last {
				branch = "└── "
				nextPrefix = prefix + "    "
			}
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			b.WriteString(prefix + branch + name + "\n")
			if e.IsDir() {
				_ = walk(filepath.Join(abs, e.Name()), nextPrefix)
			}
		}
		return nil
	}
	label := filepath.Base(base)
	if startRel != "" && startRel != "." {
		label = filepath.ToSlash(filepath.Clean(startRel))
	}
	b.WriteString(label + "/\n")
	if err := walk(base, ""); err != nil {
		return "", err
	}
	return b.String(), nil
}
func (s *Service) DiscoverProviderModels(provider string) (providers.Catalog, error) {
	return providers.DiscoverModels(provider)
}
func (s *Service) InstallProviderPackage(provider string) error {
	var pkg string
	switch provider {
	case "codex":
		pkg = "@openai/codex"
	case "claude":
		pkg = "@anthropic-ai/claude-code"
	case "gemini":
		pkg = "@google/gemini-cli"
	case "opencode":
		pkg = "@opencode/cli"
	default:
		return errors.New("this runtime uses its own installer")
	}
	if !turnLock.TryLock() {
		return errors.New("finish the active turn before changing provider runtimes")
	}
	defer turnLock.Unlock()
	if _, err := exec.LookPath("npm"); err != nil {
		return errors.New("npm is required to install this provider")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd.exe", "/d", "/c", "npm", "install", "-g", pkg+"@latest")
	} else {
		cmd = exec.CommandContext(ctx, "npm", "install", "-g", pkg+"@latest")
	}
	proc.HideWindow(cmd)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if len(detail) > 1600 {
			detail = detail[len(detail)-1600:]
		}
		return fmt.Errorf("provider installation: %w %s", err, detail)
	}
	return nil
}
