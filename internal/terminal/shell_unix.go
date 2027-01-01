//go:build linux || darwin

package terminal

import (
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"
)

type unixShell struct {
	*os.File
	cmd *exec.Cmd
}

func startShell(dir string) (shell, error) {
	binary := os.Getenv("SHELL")
	if binary == "" {
		binary = "/bin/sh"
	}
	cmd := exec.Command(binary, "-i")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		return nil, err
	}
	go func() { _ = cmd.Wait() }()
	return &unixShell{File: f, cmd: cmd}, nil
}

func (s *unixShell) Resize(cols, rows int) error {
	return pty.Setsize(s.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (s *unixShell) Close() error {
	_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP)
	return s.File.Close()
}
