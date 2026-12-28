package system

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// StateDir is where uma keeps progress and logs, created if missing
func StateDir() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(base, "uma")
	for _, sub := range []string{"logs", "installed"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// ComposeDir holds the compose projects made in uma, one folder each
func ComposeDir() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "uma", "compose"), nil
}

// LogFile is the log of one step
func LogFile(dir, name string) string {
	return filepath.Join(dir, "logs", name+".log")
}

// PackageLock is held while packages are installed or removed
func PackageLock(dir string) string {
	return filepath.Join(dir, "logs", "packages.lock")
}

// SetupLock allows one uma init or uma uninstall at a time
func SetupLock(dir string) string {
	return filepath.Join(dir, "setup.lock")
}

// LastLine returns the last non-empty line of a file, or ""
func LastLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	// only the end of the file matters
	const tail = 4096
	if info, err := f.Stat(); err == nil && info.Size() > tail {
		if _, err := f.Seek(-tail, io.SeekEnd); err != nil {
			return ""
		}
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	// progress bars use \r to redraw a line
	lines := strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == '\r' })
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}
