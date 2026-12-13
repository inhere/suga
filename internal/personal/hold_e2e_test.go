package personal

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/process"
)

// TestE2ESessionLockFree is the lock check of the host core end-to-end run (plan
// T23): after a gofer ACP job ended, the session it hosted must hold no lock.
// It only runs when SUGA_E2E_SESSION names the session; the lock root is the one
// of SUGA_HOME (what the job used). It takes the lock with a 1s wait and lets it
// go at once, so it never calls a model and never changes the session.
func TestE2ESessionLockFree(t *testing.T) {
	sessionID := os.Getenv("SUGA_E2E_SESSION")
	if sessionID == "" {
		t.Skip("SUGA_E2E_SESSION is not set (end-to-end check only)")
	}
	home, err := appconfig.ResolveSugaHome()
	if err != nil {
		t.Fatalf("resolve SUGA_HOME: %v", err)
	}
	lock, err := process.AcquireSessionLock(filepath.Join(home, "run", "locks"), sessionID, time.Second)
	if err != nil {
		t.Fatalf("session %s is still locked: %v", sessionID, err)
	}
	if err := lock.Close(); err != nil {
		t.Fatalf("release the lock: %v", err)
	}
}
