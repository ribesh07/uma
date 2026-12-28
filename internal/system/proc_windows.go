package system

import (
	"os"
	"os/exec"
)

// Detach does nothing on Windows, where uma init is not supported yet
func Detach(cmd *exec.Cmd) {}

// Lock only opens the file on Windows
func Lock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
}

// WaitLock only opens the file on Windows
func WaitLock(path string) (*os.File, error) {
	return Lock(path)
}
