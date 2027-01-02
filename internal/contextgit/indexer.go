package contextgit

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
)

// IndexReport summarizes an automatic Context Git graph scan.
type IndexReport struct {
	NodesCreated   int      `json:"nodes_created"`
	NodesUpdated   int      `json:"nodes_updated"`
	EdgesAdded     int      `json:"edges_added"`
	FilesScanned   int      `json:"files_scanned"`
	NodeIDs        []string `json:"node_ids"`
	PreservedNotes int      `json:"preserved_notes"`
}

var sourceExts = map[string]string{
	".go":   "go",
	".ts":   "ts",
	".tsx":  "ts",
	".js":   "js",
	".jsx":  "js",
	".mjs":  "js",
	".cjs":  "js",
	".py":   "py",
	".rs":   "rs",
	".java": "java",
	".cs":   "cs",
	".c":    "c",
	".cpp":  "cpp",
	".h":    "c",
	".hpp":  "cpp",
	".md":   "md",
}

var (
	reGoFunc      = regexp.MustCompile(`^func\s+(?:\([^)]+\)\s+)?([A-Z][A-Za-z0-9_]*)\s*\(`)
	reGoType      = regexp.MustCompile(`^type\s+([A-Z][A-Za-z0-9_]*)\s+`)
	reGoImport    = regexp.MustCompile(`"([^"]+)"`)
	reJSExport    = regexp.MustCompile(`^export\s+(?:default\s+)?(?:async\s+)?(?:function|class|const|let|type|interface)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reJSImport    = regexp.MustCompile(`(?:from\s+['"]([^'"]+)['"]|require\(\s*['"]([^'"]+)['"]\s*\))`)
	rePyDef       = regexp.MustCompile(`^(?:def|class)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	rePyImport    = regexp.MustCompile(`^(?:from\s+([A-Za-z0-9_.]+)\s+import|import\s+([A-Za-z0-9_.]+))`)
	reRustPub     = regexp.MustCompile(`^pub(?:\([^)]+\))?\s+(?:async\s+)?(?:fn|struct|enum|trait)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reRustUse     = regexp.MustCompile(`^use\s+(?:crate|super)::([A-Za-z0-9_:]+)`)
	reNodeIDClean = regexp.MustCompile(`[^a-z0-9_-]+`)
)

const autoIndexMarker = "<!-- aide-auto-index -->"

type scannedGroup struct {
	id       string
	relDir   string
	files    []string
	symbols  []string
	imports  []string
	excerpts []string
}

func dirToNodeID(relDir string) string {
	if relDir == "." || relDir == "" {
		return "root"
	}
	parts := strings.Split(filepath.ToSlash(relDir), "/")
	if len(parts) > 2 {
		parts = parts[len(parts)-2:]
	}
	raw := strings.ToLower(strings.Join(parts, "-"))
	clean := strings.Trim(reNodeIDClean.ReplaceAllString(raw, "-"), "-")
	if clean == "" {
		return "root"
	}
	return clean
}

// AutoIndex scans source files in root, extracts exported symbols and imports across
// common languages, groups them into domain/module nodes, resolves internal dependency
// edges, and writes .ai/graph/nodes/*.md + edges.jsonl without overwriting existing notes.
func AutoIndex(root string) (IndexReport, error) {
	if err := codespace.EnsureLayout(root); err != nil {
		return IndexReport{}, err
	}
	groups := map[string]*scannedGroup{}
	fileCount := 0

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
		ext := strings.ToLower(filepath.Ext(d.Name()))
		lang, ok := sourceExts[ext]
		if !ok {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 1024*1024 {
			return nil
		}
		rel, err := toSlashRel(root, path)
		if err != nil {
			return nil
		}
		fileCount++
		relDir := filepath.ToSlash(filepath.Dir(rel))
		id := dirToNodeID(relDir)
		g, exists := groups[id]
		if !exists {
			g = &scannedGroup{id: id, relDir: relDir}
			groups[id] = g
		}
		g.files = append(g.files, rel)
		syms, imps, excerpt := extractSymbolsAndImports(path, lang)
		g.symbols = append(g.symbols, syms...)
		g.imports = append(g.imports, imps...)
		if excerpt != "" && len(g.excerpts) < 4 {
			g.excerpts = append(g.excerpts, filepath.Base(rel)+": "+excerpt)
		}
		return nil
	})
	if err != nil {
		return IndexReport{}, err
	}

	// Build lookup map of node IDs and relDirs for resolving internal edges.
	dirToID := map[string]string{}
	ids := make([]string, 0, len(groups))
	for id, g := range groups {
		ids = append(ids, id)
		dirToID[g.relDir] = id
	}
	sort.Strings(ids)

	existingEdges, _ := ListEdges(root)
	edgeSeen := map[string]bool{}
	for _, e := range existingEdges {
		edgeSeen[e.From+"|"+e.To+"|"+e.Type] = true
	}

	gitSHA := GitHEAD(root)
	report := IndexReport{FilesScanned: fileCount, NodeIDs: ids}

	for _, id := range ids {
		g := groups[id]
		sort.Strings(g.files)
		g.symbols = uniqueSorted(g.symbols, 18)

		depsSet := map[string]bool{}
		for _, imp := range g.imports {
			impSlash := strings.TrimPrefix(filepath.ToSlash(imp), "./")
			for candDir, candID := range dirToID {
				if candID == id || candDir == "." {
					continue
				}
				if strings.HasSuffix(impSlash, "/"+candDir) || impSlash == candDir ||
					strings.Contains(impSlash, "/"+candDir+"/") ||
					(candID != "root" && strings.HasSuffix(impSlash, candID)) {
					depsSet[candID] = true
				}
			}
		}
		deps := make([]string, 0, len(depsSet))
		for d := range depsSet {
			deps = append(deps, d)
		}
		sort.Strings(deps)

		existing, readErr := GetNode(root, id)
		isCustomNote := readErr == nil && strings.TrimSpace(existing.Body) != "" && !strings.Contains(existing.Body, autoIndexMarker)
		body := ""
		if isCustomNote {
			body = existing.Body
			report.PreservedNotes++
			report.NodesUpdated++
		} else {
			var b strings.Builder
			fmt.Fprintf(&b, "%s\n# %s\n\n", autoIndexMarker, id)
			fmt.Fprintf(&b, "- Directory: `%s`\n", g.relDir)
			fmt.Fprintf(&b, "- Files: %d\n", len(g.files))
			if len(g.symbols) > 0 {
				fmt.Fprintf(&b, "- Symbols: `%s`\n", strings.Join(g.symbols, "`, `"))
			}
			if len(g.excerpts) > 0 {
				b.WriteString("\n## Excerpts\n")
				for _, ex := range g.excerpts {
					fmt.Fprintf(&b, "- %s\n", ex)
				}
			}
			body = b.String()
			if readErr == nil {
				report.NodesUpdated++
			} else {
				report.NodesCreated++
			}
		}

		node := Node{
			NodeFrontmatter: NodeFrontmatter{
				ID:             id,
				Status:         NodeFresh,
				VerifiedGitSHA: gitSHA,
				Files:          g.files,
				EdgesOut:       deps,
				LastCheckpoint: existing.LastCheckpoint,
			},
			Body: body,
		}
		if err := SaveNode(root, node); err != nil {
			return report, err
		}

		for _, dep := range deps {
			key := id + "|" + dep + "|depends_on"
			if !edgeSeen[key] {
				edgeSeen[key] = true
				if err := AddEdge(root, Edge{
					From:      id,
					To:        dep,
					Type:      "depends_on",
					Note:      "auto-indexed import",
					CreatedAt: time.Now().UTC().Format(time.RFC3339),
				}); err == nil {
					report.EdgesAdded++
				}
			}
		}
	}
	return report, nil
}

func extractSymbolsAndImports(path, lang string) ([]string, []string, string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 32*1024), 512*1024)

	var syms, imps []string
	var excerptParts []string
	lineNum := 0
	for sc.Scan() && lineNum < 600 {
		lineNum++
		raw := sc.Text()
		if lineNum == 1 {
			raw = strings.TrimPrefix(raw, "\uFEFF")
			raw = strings.TrimPrefix(raw, "\xEF\xBB\xBF")
		}
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch lang {
		case "md":
			if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
				h := strings.TrimSpace(strings.TrimLeft(line, "#"))
				if h != "" && len(h) <= 60 {
					syms = append(syms, h)
				}
			} else if len(excerptParts) < 3 && !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "<!--") {
				excerptParts = append(excerptParts, line)
			}
		case "go":
			if m := reGoFunc.FindStringSubmatch(line); len(m) > 1 {
				syms = append(syms, m[1])
			} else if m := reGoType.FindStringSubmatch(line); len(m) > 1 {
				syms = append(syms, m[1])
			} else if strings.HasPrefix(line, "import ") || (strings.HasPrefix(line, `"`) && strings.HasSuffix(line, `"`)) {
				if m := reGoImport.FindStringSubmatch(line); len(m) > 1 {
					imps = append(imps, m[1])
				}
			}
		case "ts", "js":
			if m := reJSExport.FindStringSubmatch(line); len(m) > 1 {
				syms = append(syms, m[1])
			}
			if m := reJSImport.FindStringSubmatch(line); len(m) > 1 {
				if m[1] != "" {
					imps = append(imps, m[1])
				} else if m[2] != "" {
					imps = append(imps, m[2])
				}
			}
		case "py":
			if m := rePyDef.FindStringSubmatch(line); len(m) > 1 {
				syms = append(syms, m[1])
			}
			if m := rePyImport.FindStringSubmatch(line); len(m) > 1 {
				if m[1] != "" {
					imps = append(imps, strings.ReplaceAll(m[1], ".", "/"))
				} else if m[2] != "" {
					imps = append(imps, strings.ReplaceAll(m[2], ".", "/"))
				}
			}
		case "rs":
			if m := reRustPub.FindStringSubmatch(line); len(m) > 1 {
				syms = append(syms, m[1])
			}
			if m := reRustUse.FindStringSubmatch(line); len(m) > 1 {
				imps = append(imps, strings.ReplaceAll(m[1], "::", "/"))
			}
		}
	}
	excerpt := strings.Join(excerptParts, " ")
	if len(excerpt) > 180 {
		excerpt = excerpt[:177] + "..."
	}
	return syms, imps, excerpt
}

func uniqueSorted(items []string, limit int) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, s := range items {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	if limit > 0 && len(out) > limit {
		return out[:limit]
	}
	return out
}
