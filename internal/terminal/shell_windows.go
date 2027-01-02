package terminal

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/N1N4U/AIDE/internal/proc"
	"github.com/UserExistsError/conpty"
)

type windowsShell struct {
	*conpty.ConPty
	cancel   context.CancelFunc
	once     sync.Once
	closeErr error
}

func (s *windowsShell) Close() error {
	s.once.Do(func() {
		s.cancel()
		// Kill the entire spawned shell process tree (ConPTY + children) on close.
		if pid := s.ConPty.Pid(); pid > 0 {
			kill := exec.Command("taskkill.exe", "/T", "/F", "/PID", fmt.Sprint(pid))
			proc.HideWindow(kill)
			_ = kill.Run()
		}
		s.closeErr = s.ConPty.Close()
	})
	return s.closeErr
}

func startShell(dir string) (shell, error) {
	binary, err := exec.LookPath("pwsh.exe")
	if err != nil {
		binary, err = exec.LookPath("powershell.exe")
	}
	if err != nil {
		return nil, err
	}
	p, err := conpty.Start(syscall.EscapeArg(binary)+" -NoLogo", conpty.ConPtyWorkDir(dir), conpty.ConPtyDimensions(80, 24))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	session := &windowsShell{ConPty: p, cancel: cancel}
	go func() {
		if _, err := p.Wait(ctx); err == nil {
			// Give the console output pipe time to flush before closing its handles.
			time.Sleep(150 * time.Millisecond)
			_ = session.Close()
		}
	}()
	return session, nil
}
