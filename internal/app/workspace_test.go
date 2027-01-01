package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitialThreadAndGraphAreWorkspaceData(t *testing.T) {
	config := t.TempDir()
	t.Setenv("APPDATA", config)
	t.Setenv("HOME", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	dir := t.TempDir()
	svc := NewService("test", "")
	if _, err := svc.InitCodespace(dir, "Test"); err != nil {
		t.Fatal(err)
	}

	threads, err := svc.ListThreads(dir)
	if err != nil || len(threads) != 1 || threads[0].ID != "default" || threads[0].Title != "New Thread" {
		t.Fatalf("initial threads = %+v, err = %v", threads, err)
	}
	if _, err := svc.UpdateThread(dir, "default", "rename", "Workspace discussion"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InitCodespace(dir, "Test"); err != nil {
		t.Fatal(err)
	}
	threads, err = svc.ListThreads(dir)
	if err != nil || len(threads) != 1 || threads[0].Title != "Workspace discussion" {
		t.Fatalf("reopened threads = %+v, err = %v", threads, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.go"), []byte("package auth\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveNode(dir, "auth", []string{"auth.go"}, nil, "Authentication entry point"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := svc.BuildSnapshot(dir, "code")
	if err != nil || !strings.Contains(snapshot, "auth") {
		t.Fatalf("snapshot = %q, err = %v", snapshot, err)
	}
	if _, err := svc.BuildHandoff(dir, "default", "Review auth", "code", "", []string{"auth"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".ai", "threads", "default", "handoff.md")); err != nil {
		t.Fatal(err)
	}
}
