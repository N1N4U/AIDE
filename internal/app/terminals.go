package app

import (
	"errors"
	"path/filepath"

	"github.com/N1N4U/AIDE/internal/terminal"
	"github.com/N1N4U/AIDE/internal/worktree"
)

func (s *Service) OpenTerminal(dir string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return s.terminals.Start(root.Name())
}

func (s *Service) OpenWorkspaceTerminal(dir, relative, thread string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if thread != "" {
		if err := threadIsAvailable(root, thread); err != nil {
			return "", err
		}
		expected := filepath.Join(root.Name(), ".ai", "cache", "worktrees", thread)
		trees, err := worktree.List(root.Name())
		if err != nil {
			return "", err
		}
		for _, tree := range trees {
			if filepath.Clean(tree.Path) == filepath.Clean(expected) {
				folder, err := root.OpenRoot(filepath.Join(".ai", "cache", "worktrees", thread))
				if err != nil {
					return "", err
				}
				defer folder.Close()
				return s.terminals.Start(expected)
			}
		}
		return "", errors.New("no Git worktree exists for this thread")
	}
	folder, err := root.OpenRoot(relative)
	if err != nil {
		return "", err
	}
	defer folder.Close()
	return s.terminals.Start(filepath.Join(root.Name(), relative))
}

func (s *Service) ReadTerminal(id string) (terminal.Output, error) { return s.terminals.Read(id) }
func (s *Service) WriteTerminal(id, data string) error             { return s.terminals.Write(id, data) }
func (s *Service) ResizeTerminal(id string, cols, rows int) error {
	return s.terminals.Resize(id, cols, rows)
}
func (s *Service) CloseTerminal(id string) { s.terminals.Close(id) }
func (s *Service) CloseTerminals()         { s.terminals.CloseAll() }
