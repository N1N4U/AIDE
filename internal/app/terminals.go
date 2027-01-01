package app

import "github.com/N1N4U/AIDE/internal/terminal"

func (s *Service) OpenTerminal(dir string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return s.terminals.Start(root.Name())
}

func (s *Service) ReadTerminal(id string) (terminal.Output, error) { return s.terminals.Read(id) }
func (s *Service) WriteTerminal(id, data string) error             { return s.terminals.Write(id, data) }
func (s *Service) ResizeTerminal(id string, cols, rows int) error {
	return s.terminals.Resize(id, cols, rows)
}
func (s *Service) CloseTerminal(id string) { s.terminals.Close(id) }
func (s *Service) CloseTerminals()         { s.terminals.CloseAll() }
