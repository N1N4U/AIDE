package lean

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
	_ "modernc.org/sqlite"
)

// EncodeIndexTOON formats graph nodes as compact TOON table notation.
func EncodeIndexTOON(nodes []contextgit.Node) string {
	var b strings.Builder
	fmt.Fprintf(&b, "nodes[%d]{id,status,files,deps,checkpoint}:\n", len(nodes))
	for _, n := range nodes {
		deps := strings.Join(n.EdgesOut, "|")
		cp := n.LastCheckpoint
		if cp == "" {
			cp = "-"
		}
		fileInfo := fmt.Sprintf("%d", len(n.Files))
		if len(n.Files) > 0 {
			sample := n.Files
			if len(sample) > 3 {
				sample = sample[:3]
			}
			fileInfo = fmt.Sprintf("%d(%s)", len(n.Files), strings.Join(sample, ";"))
		}
		fmt.Fprintf(&b, "  %s,%s,%s,%s,%s\n", n.ID, n.Status, fileInfo, deps, cp)
	}
	return b.String()
}

// EncodeNodeTOON formats a single node's metadata and file list in compact TOON notation.
func EncodeNodeTOON(n contextgit.Node) string {
	var b strings.Builder
	fmt.Fprintf(&b, "node: %s\nstatus: %s\n", n.ID, n.Status)
	if n.VerifiedGitSHA != "" {
		fmt.Fprintf(&b, "verified_git_sha: %s\n", n.VerifiedGitSHA)
	}
	if n.LastCheckpoint != "" {
		fmt.Fprintf(&b, "checkpoint: %s\n", n.LastCheckpoint)
	}
	if len(n.EdgesOut) > 0 {
		fmt.Fprintf(&b, "deps[%d]: %s\n", len(n.EdgesOut), strings.Join(n.EdgesOut, ","))
	}
	if len(n.Files) > 0 {
		fmt.Fprintf(&b, "files[%d]:\n", len(n.Files))
		for _, f := range n.Files {
			fmt.Fprintf(&b, "  - %s\n", f)
		}
	}
	return b.String()
}

// WriteIndexAndNodes persists .ai/index.toon and per-node .toon files.
func WriteIndexAndNodes(root string, nodes []contextgit.Node) (string, error) {
	if err := codespace.EnsureLayout(root); err != nil {
		return "", err
	}
	indexContent := EncodeIndexTOON(nodes)
	indexPath := filepath.Join(root, codespace.AIDirName, "index.toon")
	if err := os.WriteFile(indexPath, []byte(indexContent), 0o644); err != nil {
		return "", err
	}
	for _, n := range nodes {
		p := filepath.Join(root, codespace.AIDirName, "graph", "nodes", n.ID+".toon")
		if err := os.WriteFile(p, []byte(EncodeNodeTOON(n)), 0o644); err != nil {
			return "", err
		}
	}
	return indexContent, nil
}

// BuildSnapshot generates the prefix-stable .ai/snapshot.md ("custom KV cache" doc).
// Sections stay in a fixed deterministic order so providers warm their KV cache quickly.
func BuildSnapshot(root string, meta codespace.Meta, rulesBlock string, activeStage string, nodes []contextgit.Node) (string, error) {
	indexTOON, err := WriteIndexAndNodes(root, nodes)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# AIDE Snapshot\n\n")
	b.WriteString("## 1. Codespace\n")
	fmt.Fprintf(&b, "- name: %s\n- id: %s\n- schema: %d\n\n", meta.Name, meta.ID, meta.SchemaVersion)

	b.WriteString("## 2. Rules\n")
	rb := strings.TrimSpace(rulesBlock)
	if rb == "" {
		b.WriteString("- No custom rules configured.\n\n")
	} else {
		b.WriteString(rb)
		b.WriteString("\n\n")
	}

	b.WriteString("## 3. Context Graph Index (TOON)\n```toon\n")
	b.WriteString(indexTOON)
	b.WriteString("```\n\n")

	b.WriteString("## 4. Active Workflow Stage\n")
	if activeStage == "" {
		b.WriteString("- stage: none\n")
	} else {
		fmt.Fprintf(&b, "- stage: %s\n", activeStage)
	}

	out := b.String()
	snapPath := filepath.Join(root, codespace.AIDirName, "snapshot.md")
	if err := os.WriteFile(snapPath, []byte(out), 0o644); err != nil {
		return "", err
	}
	return out, nil
}

// OutputSummary is returned when bulky CLI/build/test output is sandboxed into SQLite FTS5.
type OutputSummary struct {
	Ref       string `json:"ref"`
	Label     string `json:"label"`
	ExitCode  int    `json:"exit_code"`
	LineCount int    `json:"line_count"`
	ByteCount int    `json:"byte_count"`
	Preview   string `json:"preview"`
}

// OutputStore persists bulky outputs in .ai/cache/outputs.db with FTS5 full-text search.
type OutputStore struct {
	db *sql.DB
}

// OpenOutputStore opens (or creates) <root>/.ai/cache/outputs.db.
func OpenOutputStore(root string) (*OutputStore, error) {
	if err := codespace.EnsureLayout(root); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(root, codespace.AIDirName, "cache", "outputs.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open outputs db: %w", err)
	}
	const ddl = `
CREATE TABLE IF NOT EXISTS outputs (
	ref TEXT PRIMARY KEY,
	label TEXT NOT NULL,
	exit_code INTEGER NOT NULL,
	line_count INTEGER NOT NULL,
	byte_count INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE VIRTUAL TABLE IF NOT EXISTS outputs_fts USING fts5(
	ref UNINDEXED,
	content
);`
	if _, err := db.Exec(ddl); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init outputs fts5 schema: %w", err)
	}
	return &OutputStore{db: db}, nil
}

// Close closes the underlying SQLite database.
func (s *OutputStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Store indexes raw output text and returns a compact preview + handle.
func (s *OutputStore) Store(label string, exitCode int, content string, previewLines int) (OutputSummary, error) {
	if previewLines <= 0 {
		previewLines = 15
	}
	ref := fmt.Sprintf("out_%d", time.Now().UTC().UnixNano())
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	lineCount := len(lines)
	byteCount := len(content)
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.Begin()
	if err != nil {
		return OutputSummary{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`INSERT INTO outputs (ref, label, exit_code, line_count, byte_count, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		ref, label, exitCode, lineCount, byteCount, now,
	); err != nil {
		return OutputSummary{}, err
	}
	if _, err := tx.Exec(`INSERT INTO outputs_fts (ref, content) VALUES (?, ?)`, ref, content); err != nil {
		return OutputSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return OutputSummary{}, err
	}

	preview := buildPreview(lines, previewLines)
	return OutputSummary{
		Ref:       ref,
		Label:     label,
		ExitCode:  exitCode,
		LineCount: lineCount,
		ByteCount: byteCount,
		Preview:   preview,
	}, nil
}

// Search queries indexed outputs via FTS5, optionally scoped to a single ref.
func (s *OutputStore) Search(ref, query string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 5
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("search query is required")
	}
	var rows *sql.Rows
	var err error
	if ref != "" {
		rows, err = s.db.Query(
			`SELECT snippet(outputs_fts, 1, '[', ']', ' ... ', 24) FROM outputs_fts WHERE ref = ? AND outputs_fts MATCH ? LIMIT ?`,
			ref, query, limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT snippet(outputs_fts, 1, '[', ']', ' ... ', 24) FROM outputs_fts WHERE outputs_fts MATCH ? LIMIT ?`,
			query, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var snippets []string
	for rows.Next() {
		var snip string
		if err := rows.Scan(&snip); err != nil {
			return nil, err
		}
		snippets = append(snippets, snip)
	}
	return snippets, rows.Err()
}

func buildPreview(lines []string, maxLines int) string {
	if len(lines) <= maxLines {
		return strings.Join(lines, "\n")
	}
	head := maxLines / 2
	tail := maxLines - head
	out := make([]string, 0, maxLines+1)
	out = append(out, lines[:head]...)
	out = append(out, fmt.Sprintf("... (%d lines omitted — use lean_search to query) ...", len(lines)-maxLines))
	out = append(out, lines[len(lines)-tail:]...)
	return strings.Join(out, "\n")
}
