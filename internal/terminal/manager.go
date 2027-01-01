package terminal

import (
	"errors"
	"io"
	"sync"

	"github.com/google/uuid"
)

type shell interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
}

type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
}

type session struct {
	pty     shell
	mu      sync.Mutex
	control sync.Mutex
	output  []byte
	exited  bool
}

type Output struct {
	Data   []byte `json:"data"`
	Exited bool   `json:"exited"`
}

func (m *Manager) Start(dir string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sessions) >= 32 {
		return "", errors.New("close a terminal before opening another")
	}
	p, err := startShell(dir)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	s := &session{pty: p}
	if m.sessions == nil {
		m.sessions = make(map[string]*session)
	}
	m.sessions[id] = s
	go s.read()
	return id, nil
}

func (s *session) read() {
	buf := make([]byte, 16384)
	for {
		n, err := s.pty.Read(buf)
		s.mu.Lock()
		s.output = append(s.output, buf[:n]...)
		const limit = 1024 * 1024
		if len(s.output) > limit {
			s.output = append(s.output[:0], s.output[len(s.output)-limit:]...)
		}
		s.exited = err != nil
		s.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func (m *Manager) get(id string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[id]; s != nil {
		return s, nil
	}
	return nil, errors.New("terminal session is closed")
}

func (m *Manager) Read(id string) (Output, error) {
	s, err := m.get(id)
	if err != nil {
		return Output{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Output{Data: s.output, Exited: s.exited}
	s.output = nil
	return out, nil
}

func (m *Manager) Write(id, data string) error {
	if len(data) > 65536 {
		return errors.New("terminal input exceeds 64 KiB")
	}
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.control.Lock()
	defer s.control.Unlock()
	_, err = io.WriteString(s.pty, data)
	return err
}

func (m *Manager) Resize(id string, cols, rows int) error {
	if cols < 1 || rows < 1 || cols > 1000 || rows > 1000 {
		return errors.New("invalid terminal size")
	}
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.control.Lock()
	defer s.control.Unlock()
	return s.pty.Resize(cols, rows)
}

func (m *Manager) Close(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if s != nil {
		_ = s.pty.Close()
	}
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	sessions := m.sessions
	m.sessions = nil
	m.mu.Unlock()
	for _, s := range sessions {
		_ = s.pty.Close()
	}
}
