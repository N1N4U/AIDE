package codespace

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const (
	AIDirName     = ".ai"
	MetaFileName  = "codespace.json"
	SchemaVersion = 1
)

// Meta is the portable identity file stored at <project>/.ai/codespace.json.
// It contains zero machine-specific paths so the project folder can move freely.
type Meta struct {
	ID            string `json:"id"`
	SchemaVersion int    `json:"schema_version"`
	Name          string `json:"name"`
	CreatedAt     string `json:"created_at"`
}

// Entry represents a codespace tracked in the machine-local SQLite registry.
type Entry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	UpdatedAt string `json:"updated_at"`
}

// GlobalDir returns the machine-local AIDE data directory (%AppData%\AIDE on Windows).
// Set AIDE_HOME to override (useful for tests and portable setups).
func GlobalDir() (string, error) {
	if env := os.Getenv("AIDE_HOME"); env != "" {
		return env, os.MkdirAll(env, 0o755)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	dir := filepath.Join(base, "AIDE")
	return dir, os.MkdirAll(dir, 0o755)
}

// Registry maps stable codespace UUIDs to their last known absolute folder path.
type Registry struct {
	db *sql.DB
}

// OpenRegistry opens (or creates) the SQLite registry at <globalDir>/registry.db.
func OpenRegistry(dbPath string) (*Registry, error) {
	if dbPath == "" {
		dir, err := GlobalDir()
		if err != nil {
			return nil, err
		}
		dbPath = filepath.Join(dir, "registry.db")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open registry db: %w", err)
	}
	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Registry{db: db}, nil
}

func initSchema(db *sql.DB) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS codespaces (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	path TEXT NOT NULL,
	updated_at TEXT NOT NULL
);`
	_, err := db.Exec(ddl)
	return err
}

// Close closes the underlying SQLite connection.
func (r *Registry) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// Upsert records or updates a codespace's local path.
func (r *Registry) Upsert(meta Meta, absPath string) error {
	cleanPath, err := filepath.Abs(absPath)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	const q = `
INSERT INTO codespaces (id, name, path, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	name = excluded.name,
	path = excluded.path,
	updated_at = excluded.updated_at;`
	_, err = r.db.Exec(q, meta.ID, meta.Name, cleanPath, now)
	return err
}

// GetByID retrieves a registered codespace by UUID.
func (r *Registry) GetByID(id string) (Entry, error) {
	var e Entry
	err := r.db.QueryRow(
		`SELECT id, name, path, updated_at FROM codespaces WHERE id = ?`, id,
	).Scan(&e.ID, &e.Name, &e.Path, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, fmt.Errorf("codespace %q not found in registry", id)
	}
	return e, err
}

// List returns all registered codespaces ordered by most recently updated.
func (r *Registry) List() ([]Entry, error) {
	rows, err := r.db.Query(`SELECT id, name, path, updated_at FROM codespaces ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.Name, &e.Path, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EnsureLayout creates the portable .ai/ directory skeleton and .ai/.gitignore.
func EnsureLayout(root string) error {
	dirs := []string{
		filepath.Join(root, AIDirName),
		filepath.Join(root, AIDirName, "graph", "nodes"),
		filepath.Join(root, AIDirName, "threads"),
		filepath.Join(root, AIDirName, "checkpoints"),
		filepath.Join(root, AIDirName, "cache"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	giPath := filepath.Join(root, AIDirName, ".gitignore")
	if _, err := os.Stat(giPath); os.IsNotExist(err) {
		if err := os.WriteFile(giPath, []byte("cache/\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ReadMeta loads <root>/.ai/codespace.json.
func ReadMeta(root string) (Meta, error) {
	p := filepath.Join(root, AIDirName, MetaFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, fmt.Errorf("parse %s: %w", p, err)
	}
	if m.ID == "" {
		return Meta{}, fmt.Errorf("%s missing id", p)
	}
	return m, nil
}

// WriteMeta saves <root>/.ai/codespace.json.
func WriteMeta(root string, m Meta) error {
	if err := EnsureLayout(root); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(root, AIDirName, MetaFileName), data, 0o644)
}

// Init initializes (or re-registers) a codespace at root and returns its Meta.
func Init(root string, name string, reg *Registry) (Meta, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Meta{}, err
	}
	if err := EnsureLayout(absRoot); err != nil {
		return Meta{}, err
	}
	m, err := ReadMeta(absRoot)
	if err != nil {
		if name == "" {
			name = filepath.Base(absRoot)
		}
		m = Meta{
			ID:            uuid.NewString(),
			SchemaVersion: SchemaVersion,
			Name:          name,
			CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		}
		if err := WriteMeta(absRoot, m); err != nil {
			return Meta{}, err
		}
	}
	if reg != nil {
		if err := reg.Upsert(m, absRoot); err != nil {
			return Meta{}, err
		}
	}
	_ = EnsureAgentsStub(absRoot, m.Name)
	return m, nil
}

// EnsureAgentsStub writes a compact AGENTS.md guide (only if missing) so standalone
// AI CLIs opened in this folder automatically discover AIDE's .ai/ context.
func EnsureAgentsStub(absRoot, name string) error {
	p := filepath.Join(absRoot, "AGENTS.md")
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	stub := fmt.Sprintf(`<!-- AIDE:BEGIN -->
# %s — Agent Instructions (AIDE)

This repository uses AIDE's portable Context Git under `+"`.ai/`"+`.

1. Read `+"`.ai/snapshot.md`"+` first for the codespace summary, rules, and compact graph index.
2. Read `+"`.ai/index.toon`"+` and relevant `+"`.ai/graph/nodes/<id>.md`"+` files before editing.
3. Follow `+"`.ai/rules.md`"+` (workflow stages & verification gates).
4. Optional MCP server: run `+"`aide-cli mcp -dir .`"+` for live tools (`+"`aide_snapshot`"+`, `+"`aide_get_node`"+`, `+"`aide_index_graph`"+`, `+"`aide_checkpoint`"+`).
<!-- AIDE:END -->
`, name)
	return os.WriteFile(p, []byte(stub), 0o644)
}

// Relocate reads the portable UUID from a moved project folder and updates the global registry.
func Relocate(newRoot string, reg *Registry) (Meta, error) {
	absRoot, err := filepath.Abs(newRoot)
	if err != nil {
		return Meta{}, err
	}
	m, err := ReadMeta(absRoot)
	if err != nil {
		return Meta{}, fmt.Errorf("cannot relocate %s (no valid .ai/codespace.json): %w", absRoot, err)
	}
	if reg == nil {
		return Meta{}, errors.New("registry is required to relocate codespace")
	}
	if err := reg.Upsert(m, absRoot); err != nil {
		return Meta{}, err
	}
	return m, nil
}
func (r *Registry) Remove(id string) error {
	_, err := r.db.Exec("DELETE FROM codespaces WHERE id = ?", id)
	return err
}
