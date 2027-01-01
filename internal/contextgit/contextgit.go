package contextgit

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/proc"
	"gopkg.in/yaml.v3"
)

const (
	NodeFresh       = "fresh"
	NodeStale       = "stale"
	NodeNeedsReview = "needs_review"

	maxHashFileSize = 5 * 1024 * 1024 // 5 MB safety limit
)

var defaultIgnoredDirs = map[string]bool{
	".git":         true,
	".ai":          true,
	"node_modules": true,
	"dist":         true,
	"bin":          true,
	"target":       true,
	".next":        true,
	".vscode":      true,
	".idea":        true,
}

// NodeFrontmatter is the YAML metadata header on .ai/graph/nodes/<id>.md.
type NodeFrontmatter struct {
	ID             string   `yaml:"id" json:"id"`
	Status         string   `yaml:"status" json:"status"`
	VerifiedGitSHA string   `yaml:"verified_git_sha,omitempty" json:"verified_git_sha,omitempty"`
	Files          []string `yaml:"files,omitempty" json:"files,omitempty"`
	EdgesOut       []string `yaml:"edges_out,omitempty" json:"edges_out,omitempty"`
	LastCheckpoint string   `yaml:"last_checkpoint,omitempty" json:"last_checkpoint,omitempty"`
}

// Node combines frontmatter metadata with its concise Markdown body.
type Node struct {
	NodeFrontmatter
	Body string `json:"body"`
}

// Edge represents a typed relationship in .ai/graph/edges.jsonl.
type Edge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Type      string `json:"type"` // calls | depends_on | decided_by | invalidated_by
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"created_at"`
}

// FileRecord tracks a file's content hash and owning graph nodes in checkpoints/files.json.
type FileRecord struct {
	SHA256  string   `json:"sha256"`
	Size    int64    `json:"size"`
	MTimeNS int64    `json:"mtime_ns"`
	NodeIDs []string `json:"node_ids,omitempty"`
}

// CommitRecord is an append-only Context Git entry stored in checkpoints/commits.jsonl.
type CommitRecord struct {
	ID        string   `json:"id"`
	ParentID  string   `json:"parent_id,omitempty"`
	Message   string   `json:"message"`
	GitSHA    string   `json:"git_sha,omitempty"`
	CreatedAt string   `json:"created_at"`
	Added     []string `json:"added,omitempty"`
	Modified  []string `json:"modified,omitempty"`
	Deleted   []string `json:"deleted,omitempty"`
	Nodes     []string `json:"nodes,omitempty"`
	StaleHits []string `json:"stale_hits,omitempty"`
}

// DriftReport summarizes differences between current workspace files and files.json.
type DriftReport struct {
	Added      []string `json:"added,omitempty"`
	Modified   []string `json:"modified,omitempty"`
	Deleted    []string `json:"deleted,omitempty"`
	StaleNodes []string `json:"stale_nodes,omitempty"`
	HasGit     bool     `json:"has_git"`
	GitSHA     string   `json:"git_sha,omitempty"`
}

// ThreadMeta is stored at .ai/threads/<id>/meta.json.
type ThreadMeta struct {
	Pinned          bool     `json:"pinned,omitempty"`
	Unread          bool     `json:"unread,omitempty"`
	Archived        bool     `json:"archived,omitempty"`
	Deleted         bool     `json:"deleted,omitempty"`
	Retitle         bool     `json:"retitle,omitempty"`
	ParentID        string   `json:"parent_id,omitempty"`
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	ActiveNodes     []string `json:"active_nodes,omitempty"`
	Branch          string   `json:"branch,omitempty"`
	ProviderHistory []string `json:"provider_history,omitempty"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

func aiPath(root string, elems ...string) string {
	parts := append([]string{root, codespace.AIDirName}, elems...)
	return filepath.Join(parts...)
}

func toSlashRel(root, absPath string) (string, error) {
	rel, err := filepath.Rel(root, absPath)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// HasGit returns true if root contains a .git directory or file (worktrees).
func HasGit(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".git"))
	return err == nil
}

// GitHEAD returns the short current commit SHA, or "" if not a Git repo.
func GitHEAD(root string) string {
	if !HasGit(root) {
		return ""
	}
	cmd := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD")
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// GitDiffSince returns a unified diff for specific files since a given commit SHA.
func GitDiffSince(root, sinceSHA string, relFiles []string) (string, error) {
	if !HasGit(root) || sinceSHA == "" {
		return "", errors.New("git repo or base SHA unavailable")
	}
	args := []string{"-C", root, "diff", sinceSHA, "--"}
	args = append(args, relFiles...)
	cmd := exec.Command("git", args...)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// SaveNode writes a graph node to .ai/graph/nodes/<id>.md.
func SaveNode(root string, n Node) error {
	if n.ID == "" {
		return errors.New("node id is required")
	}
	if n.Status == "" {
		n.Status = NodeFresh
	}
	for i, f := range n.Files {
		n.Files[i] = filepath.ToSlash(filepath.Clean(f))
	}
	if err := codespace.EnsureLayout(root); err != nil {
		return err
	}
	fmBytes, err := yaml.Marshal(n.NodeFrontmatter)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(fmBytes)
	buf.WriteString("---\n")
	body := strings.TrimSpace(n.Body)
	if body != "" {
		buf.WriteString(body)
		buf.WriteString("\n")
	}
	return os.WriteFile(aiPath(root, "graph", "nodes", n.ID+".md"), buf.Bytes(), 0o644)
}

// GetNode reads a graph node from .ai/graph/nodes/<id>.md.
func GetNode(root, id string) (Node, error) {
	p := aiPath(root, "graph", "nodes", id+".md")
	data, err := os.ReadFile(p)
	if err != nil {
		return Node{}, err
	}
	return parseNodeMarkdown(id, data)
}

func parseNodeMarkdown(fallbackID string, data []byte) (Node, error) {
	text := string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
	var n Node
	if strings.HasPrefix(text, "---\n") {
		rest := text[4:]
		if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
			fm := rest[:idx]
			n.Body = strings.TrimSpace(rest[idx+5:])
			if err := yaml.Unmarshal([]byte(fm), &n.NodeFrontmatter); err != nil {
				return Node{}, fmt.Errorf("parse node frontmatter: %w", err)
			}
		} else {
			n.Body = strings.TrimSpace(text)
		}
	} else {
		n.Body = strings.TrimSpace(text)
	}
	if n.ID == "" {
		n.ID = fallbackID
	}
	if n.Status == "" {
		n.Status = NodeFresh
	}
	return n, nil
}

// ListNodes returns all graph nodes sorted by ID.
func ListNodes(root string) ([]Node, error) {
	dir := aiPath(root, "graph", "nodes")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Node
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".md")
		n, err := GetNode(root, id)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// AddEdge appends a typed edge to .ai/graph/edges.jsonl.
func AddEdge(root string, edge Edge) error {
	if edge.From == "" || edge.To == "" || edge.Type == "" {
		return errors.New("edge requires from, to, and type")
	}
	if edge.CreatedAt == "" {
		edge.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if err := codespace.EnsureLayout(root); err != nil {
		return err
	}
	return appendJSONL(aiPath(root, "graph", "edges.jsonl"), edge)
}

// ListEdges reads all edges from .ai/graph/edges.jsonl.
func ListEdges(root string) ([]Edge, error) {
	var out []Edge
	err := readJSONL(aiPath(root, "graph", "edges.jsonl"), func(b []byte) error {
		var e Edge
		if err := json.Unmarshal(b, &e); err != nil {
			return err
		}
		out = append(out, e)
		return nil
	})
	return out, err
}

// LoadFiles reads .ai/checkpoints/files.json (returns empty map if absent).
func LoadFiles(root string) (map[string]FileRecord, error) {
	p := aiPath(root, "checkpoints", "files.json")
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return map[string]FileRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string]FileRecord
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]FileRecord{}
	}
	return m, nil
}

func saveFiles(root string, m map[string]FileRecord) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(aiPath(root, "checkpoints", "files.json"), data, 0o644)
}

// ListCommits returns all append-only Context Git commits.
func ListCommits(root string) ([]CommitRecord, error) {
	var out []CommitRecord
	err := readJSONL(aiPath(root, "checkpoints", "commits.jsonl"), func(b []byte) error {
		var c CommitRecord
		if err := json.Unmarshal(b, &c); err != nil {
			return err
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

func scanWorkspace(root string, prev map[string]FileRecord, fileToNodes map[string][]string) (map[string]FileRecord, []string, []string, []string, error) {
	curr := make(map[string]FileRecord)
	var added, modified, deleted []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != root && defaultIgnoredDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxHashFileSize {
			return nil
		}
		rel, err := toSlashRel(root, path)
		if err != nil {
			return nil
		}
		mtime := info.ModTime().UnixNano()
		rec := FileRecord{
			Size:    info.Size(),
			MTimeNS: mtime,
			NodeIDs: fileToNodes[rel],
		}
		old, existed := prev[rel]
		if existed && old.Size == rec.Size && old.MTimeNS == rec.MTimeNS && old.SHA256 != "" {
			rec.SHA256 = old.SHA256
		} else {
			sum, err := hashFileSHA256(path)
			if err != nil {
				return nil
			}
			rec.SHA256 = sum
		}
		curr[rel] = rec
		if !existed {
			added = append(added, rel)
		} else if old.SHA256 != rec.SHA256 {
			modified = append(modified, rel)
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for rel := range prev {
		if _, ok := curr[rel]; !ok {
			deleted = append(deleted, rel)
		}
	}
	sort.Strings(added)
	sort.Strings(modified)
	sort.Strings(deleted)
	return curr, added, modified, deleted, nil
}

func buildFileToNodes(nodes []Node) map[string][]string {
	m := map[string][]string{}
	for _, n := range nodes {
		for _, f := range n.Files {
			rel := filepath.ToSlash(filepath.Clean(f))
			m[rel] = append(m[rel], n.ID)
		}
	}
	return m
}

func affectedNodes(fileToNodes map[string][]string, changed ...[]string) []string {
	seen := map[string]bool{}
	for _, group := range changed {
		for _, rel := range group {
			for _, id := range fileToNodes[rel] {
				seen[id] = true
			}
		}
	}
	var out []string
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// DetectDrift compares current workspace files against the last checkpoint without writing a commit.
func DetectDrift(root string) (DriftReport, error) {
	prev, err := LoadFiles(root)
	if err != nil {
		return DriftReport{}, err
	}
	nodes, err := ListNodes(root)
	if err != nil {
		return DriftReport{}, err
	}
	fileToNodes := buildFileToNodes(nodes)
	_, added, modified, deleted, err := scanWorkspace(root, prev, fileToNodes)
	if err != nil {
		return DriftReport{}, err
	}
	return DriftReport{
		Added:      added,
		Modified:   modified,
		Deleted:    deleted,
		StaleNodes: affectedNodes(fileToNodes, added, modified, deleted),
		HasGit:     HasGit(root),
		GitSHA:     GitHEAD(root),
	}, nil
}

// Checkpoint deterministically hashes changed files, updates Context Git state,
// and marks owning nodes fresh (if listed in verifiedNodes) or stale (if drifted externally).
func Checkpoint(root, message string, verifiedNodes []string) (CommitRecord, error) {
	if err := codespace.EnsureLayout(root); err != nil {
		return CommitRecord{}, err
	}
	prev, err := LoadFiles(root)
	if err != nil {
		return CommitRecord{}, err
	}
	nodes, err := ListNodes(root)
	if err != nil {
		return CommitRecord{}, err
	}
	commits, err := ListCommits(root)
	if err != nil {
		return CommitRecord{}, err
	}

	fileToNodes := buildFileToNodes(nodes)
	curr, added, modified, deleted, err := scanWorkspace(root, prev, fileToNodes)
	if err != nil {
		return CommitRecord{}, err
	}
	touched := affectedNodes(fileToNodes, added, modified, deleted)

	verifiedSet := map[string]bool{}
	for _, id := range verifiedNodes {
		verifiedSet[id] = true
	}

	var parentID string
	if len(commits) > 0 {
		parentID = commits[len(commits)-1].ID
	}
	cpID := fmt.Sprintf("cp_%04d", len(commits)+1)
	gitSHA := GitHEAD(root)

	var staleHits []string
	nodeByID := map[string]Node{}
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}
	for _, id := range touched {
		n := nodeByID[id]
		if verifiedSet[id] {
			n.Status = NodeFresh
			n.VerifiedGitSHA = gitSHA
			n.LastCheckpoint = cpID
		} else {
			n.Status = NodeStale
			staleHits = append(staleHits, id)
		}
		if err := SaveNode(root, n); err != nil {
			return CommitRecord{}, err
		}
	}
	for id := range verifiedSet {
		if n, ok := nodeByID[id]; ok && n.LastCheckpoint != cpID {
			n.Status = NodeFresh
			n.VerifiedGitSHA = gitSHA
			n.LastCheckpoint = cpID
			if err := SaveNode(root, n); err != nil {
				return CommitRecord{}, err
			}
		}
	}

	if message == "" {
		message = fmt.Sprintf("auto checkpoint (%d added, %d modified, %d deleted)", len(added), len(modified), len(deleted))
	}
	rec := CommitRecord{
		ID:        cpID,
		ParentID:  parentID,
		Message:   message,
		GitSHA:    gitSHA,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Added:     added,
		Modified:  modified,
		Deleted:   deleted,
		Nodes:     touched,
		StaleHits: staleHits,
	}
	if err := saveFiles(root, curr); err != nil {
		return CommitRecord{}, err
	}
	if err := appendJSONL(aiPath(root, "checkpoints", "commits.jsonl"), rec); err != nil {
		return CommitRecord{}, err
	}
	return rec, nil
}

// CreateThread creates .ai/threads/<id>/ with meta.json and empty handoff.md.
func CreateThread(root, id, title string, activeNodes []string) (ThreadMeta, error) {
	return CreateChildThread(root, id, title, "", activeNodes)
}

func CreateChildThread(root, id, title, parent string, activeNodes []string) (ThreadMeta, error) {
	if id == "" {
		return ThreadMeta{}, errors.New("thread id is required")
	}
	dir := aiPath(root, "threads", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ThreadMeta{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	meta := ThreadMeta{
		ID:          id,
		Title:       title,
		ParentID:    parent,
		ActiveNodes: activeNodes,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return ThreadMeta{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), append(data, '\n'), 0o644); err != nil {
		return ThreadMeta{}, err
	}
	handoffPath := filepath.Join(dir, "handoff.md")
	if _, err := os.Stat(handoffPath); os.IsNotExist(err) {
		_ = os.WriteFile(handoffPath, []byte("# Handoff\n\n_No handoff generated yet._\n"), 0o644)
	}
	return meta, nil
}

// WriteHandoff saves a structured handoff packet for switching AI providers or resuming work.
func WriteHandoff(root, threadID, content string) (string, error) {
	dir := aiPath(root, "threads", threadID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "handoff.md")
	if err := os.WriteFile(p, []byte(strings.TrimSpace(content)+"\n"), 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// ListThreads returns all thread metadata sorted by ID.
func ListThreads(root string) ([]ThreadMeta, error) {
	dir := aiPath(root, "threads")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []ThreadMeta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var m ThreadMeta
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func hashFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func appendJSONL(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

func readJSONL(path string, fn func([]byte) error) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := fn(line); err != nil {
			return err
		}
	}
	return sc.Err()
}
