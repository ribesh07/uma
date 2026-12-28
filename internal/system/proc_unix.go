//go:build !windows

package system

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// ErrLocked means another uma process holds the lock
var ErrLocked = errors.New("another uma init or uninstall is already running")

// Detach moves cmd to its own process group, so Ctrl+C does not reach it
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// Lock takes an exclusive lock, freed by the kernel if uma dies
func Lock(path string) (*os.File, error) {
	f, err := flock(path, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, ErrLocked
	}
	return f, err
}

// WaitLock waits until the lock is free, then takes it
func WaitLock(path string) (*os.File, error) {
	return flock(path, syscall.LOCK_EX)
}

func flock(path string, how int) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), how)
		// a signal can wake the wait too early
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// FreeSpace returns the free bytes on the disk that holds path
func FreeSpace(path string) (uint64, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return 0, err
	}
	return fs.Bavail * uint64(fs.Bsize), nil
}
