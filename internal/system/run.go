package system

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

// The outer shell keeps the lock open as file 3. The script itself runs with
// file 3 closed, so a server it starts cannot hold the lock forever.
const holdLock = `sh -c "$1" 3>&-; exit $?`

// RunScript runs a shell script that keeps going even if uma exits.
// Output goes straight to a file, so there is no pipe to break.
// The script holds lockFile until it ends, even when uma is gone. The next
// uma waits here, so two installs never fight over the package manager.
func RunScript(script, logFile, lockFile string) error {
	lock, err := WaitLock(lockFile)
	if err != nil {
		return err
	}
	defer lock.Close()

	out, err := OpenLog(logFile)
	if err != nil {
		return err
	}
	defer out.Close()

	cmd := exec.Command("sh", "-c", holdLock, "uma", script)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.ExtraFiles = []*os.File{lock} // becomes file 3
	Detach(cmd)
	return cmd.Run()
}

// OpenLog creates an empty log file for one install step
func OpenLog(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY|os.O_APPEND, 0o600)
}

// AskSudo asks for the password once, on the normal terminal
func AskSudo() error {
	if _, err := exec.LookPath("sudo"); err != nil {
		return errors.New("sudo is not installed, install it or run uma as root")
	}
	// no question when sudo already works without a password
	if exec.Command("sudo", "-n", "true").Run() == nil {
		return nil
	}
	cmd := exec.Command("sudo", "-v")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// KeepSudo refreshes the sudo login until ctx ends
func KeepSudo(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// a failure here shows up later as a clear install error
			_ = exec.CommandContext(ctx, "sudo", "-n", "-v").Run()
		}
	}
}
