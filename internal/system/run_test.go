//go:build !windows

package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRunScriptWritesLogAndReportsFailure(t *testing.T) {
	log := filepath.Join(t.TempDir(), "x.log")
	err := RunScript("echo one; printf '10%%\\r50%%\\n\\n'; exit 3", log, filepath.Join(t.TempDir(), "lock"))
	if err == nil {
		t.Error("want an error for exit code 3")
	}
	if got := LastLine(log); got != "50%" {
		t.Errorf("last line = %q, want 50%%", got)
	}
}

func TestLockAllowsOneOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); !errors.Is(err, ErrLocked) {
		t.Errorf("second lock: %v, want ErrLocked", err)
	}
	first.Close()
	again, err := Lock(path)
	if err != nil {
		t.Fatalf("lock after close: %v", err)
	}
	again.Close()
}

// the test starts itself as a uma that dies in the middle of an install
func TestInstallKeepsLockAfterUmaDies(t *testing.T) {
	if dir := os.Getenv("UMA_TEST_DIR"); dir != "" {
		go func() { _ = RunScript("touch started; sleep 1; touch finished", "log", "lock") }()
		for !exists("started") {
			time.Sleep(5 * time.Millisecond)
		}
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	}

	dir := t.TempDir()
	uma := exec.Command(os.Args[0], "-test.run", t.Name())
	uma.Dir, uma.Env = dir, append(os.Environ(), "UMA_TEST_DIR="+dir)
	if out, err := uma.CombinedOutput(); err == nil || !exists(filepath.Join(dir, "started")) {
		t.Fatalf("the fake uma was not killed: %v\n%s", err, out)
	}

	if _, err := Lock(filepath.Join(dir, "lock")); !errors.Is(err, ErrLocked) {
		t.Fatalf("lock while the install goes on: %v, want ErrLocked", err)
	}
	lock, err := WaitLock(filepath.Join(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if !exists(filepath.Join(dir, "finished")) {
		t.Error("the lock was free before the install finished")
	}
}

func TestServerStartedByInstallDoesNotKeepLock(t *testing.T) {
	dir := t.TempDir()
	if err := RunScript("sleep 5 & exit 0", filepath.Join(dir, "log"), filepath.Join(dir, "lock")); err != nil {
		t.Fatal(err)
	}
	lock, err := Lock(filepath.Join(dir, "lock"))
	if err != nil {
		t.Fatalf("a background server holds the lock: %v", err)
	}
	lock.Close()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
