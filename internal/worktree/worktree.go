package worktree

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/N1N4U/AIDE/internal/proc"
)

// Info represents a Git worktree attached to a repository.
type Info struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

// Create creates an isolated Git worktree for a thread under <root>/.ai/cache/worktrees/<threadID>.
func Create(root, threadID, branch string) (Info, error) {
	if !contextgit.HasGit(root) {
		return Info{}, errors.New("repository does not use Git")
	}
	if threadID == "" {
		return Info{}, errors.New("thread id is required")
	}
	if branch == "" {
		branch = "aide/" + threadID
	}
	wtPath := filepath.Join(root, ".ai", "cache", "worktrees", threadID)
	cmd := exec.Command("git", "-C", root, "worktree", "add", "-b", branch, wtPath)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return Info{}, fmt.Errorf("git worktree add failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return Info{Path: wtPath, Branch: branch}, nil
}

// List returns active Git worktrees for root.
func List(root string) ([]Info, error) {
	if !contextgit.HasGit(root) {
		return nil, nil
	}
	cmd := exec.Command("git", "-C", root, "worktree", "list", "--porcelain")
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var list []Info
	var curr Info
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			curr = Info{Path: strings.TrimPrefix(line, "worktree ")}
		case strings.HasPrefix(line, "branch "):
			curr.Branch = strings.TrimPrefix(line, "branch refs/heads/")
		case line == "":
			if curr.Path != "" {
				list = append(list, curr)
				curr = Info{}
			}
		}
	}
	if curr.Path != "" {
		list = append(list, curr)
	}
	return list, nil
}

// Remove removes an isolated Git worktree cleanly.
func Remove(root, wtPath string) error {
	if !contextgit.HasGit(root) {
		return errors.New("repository does not use Git")
	}
	cmd := exec.Command("git", "-C", root, "worktree", "remove", "--force", wtPath)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree remove failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}
