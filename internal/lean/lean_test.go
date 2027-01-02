package lean

import (
	"strings"
	"testing"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
)

func TestEncodeTOONAndSnapshot(t *testing.T) {
	root := t.TempDir()
	meta := codespace.Meta{ID: "uuid-1", SchemaVersion: 1, Name: "AIDE"}
	nodes := []contextgit.Node{
		{
			NodeFrontmatter: contextgit.NodeFrontmatter{
				ID:             "auth",
				Status:         contextgit.NodeFresh,
				Files:          []string{"a.go", "b.go"},
				EdgesOut:       []string{"db"},
				LastCheckpoint: "cp_0001",
			},
		},
	}
	snap, err := BuildSnapshot(root, meta, "- Be concise.", "code", nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap, "nodes[1]{id,status,files,deps,checkpoint}:") {
		t.Fatalf("snapshot missing TOON index header:\n%s", snap)
	}
	if !strings.Contains(snap, "auth,fresh,2(a.go;b.go),db,cp_0001") {
		t.Fatalf("snapshot missing auth TOON row:\n%s", snap)
	}
}

func TestOutputStoreFTS5(t *testing.T) {
	root := t.TempDir()
	store, err := OpenOutputStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	var b strings.Builder
	for i := 0; i < 40; i++ {
		b.WriteString("info: compiling module\n")
	}
	b.WriteString("ERROR: authentication token signature mismatch\n")
	sum, err := store.Store("go-build", 1, b.String(), 6)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Ref == "" || !strings.Contains(sum.Preview, "omitted") {
		t.Fatalf("expected truncated preview with ref, got %+v", sum)
	}
	matches, err := store.Search(sum.Ref, "signature", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatalf("expected FTS5 match for 'signature'")
	}
}
