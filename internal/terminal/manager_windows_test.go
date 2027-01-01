package terminal

import (
	"strings"
	"testing"
	"time"
)

func TestPowerShellKeepsStateAcrossInputs(t *testing.T) {
	var manager Manager
	id, err := manager.Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.CloseAll)
	if err := manager.Resize(id, 100, 24); err != nil {
		t.Fatal(err)
	}
	if err := manager.Write(id, "$aideSmoke = 'aide-pty'\r"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Write(id, "Write-Output ($aideSmoke + '-ok')\r"); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(12 * time.Second)
	var combined strings.Builder
	for time.Now().Before(end) {
		out, err := manager.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		combined.Write(out.Data)
		if strings.Contains(combined.String(), "aide-pty-ok") {
			return
		}
		if out.Exited {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("persistent shell did not produce the expected output")
}
