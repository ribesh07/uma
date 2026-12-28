package versions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// marker lets uninstall find the line again
const marker = " # added by uma"

// ShellSetup returns the start file of the user's shell and the line it needs
func (m *Manager) ShellSetup() (file, line string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	switch shell := filepath.Base(os.Getenv("SHELL")); shell {
	case "bash":
		return filepath.Join(home, ".bashrc"), `eval "$('` + m.path + `' activate bash)"` + marker, nil
	case "zsh":
		dir := os.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		return filepath.Join(dir, ".zshrc"), `eval "$('` + m.path + `' activate zsh)"` + marker, nil
	case "fish":
		return filepath.Join(home, ".config", "fish", "config.fish"), `'` + m.path + `' activate fish | source` + marker, nil
	default:
		return filepath.Join(home, ".profile"), `export PATH="` + shimsDir() + `:$PATH"` + marker, nil
	}
}

// HasShellLine tells if the line is already there
func HasShellLine(file, line string) bool {
	data, err := os.ReadFile(file)
	return err == nil && strings.Contains(string(data), line)
}

// AddShellLine appends the line, the rest of the file is not touched
func AddShellLine(file, line string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\n" + line + "\n")
	return errors.Join(err, f.Close())
}

// removeShellLine drops only the lines that uma added
func removeShellLine() error {
	file, _, err := (&Manager{}).ShellSetup()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	cleaned := withoutMarked(string(data))
	if cleaned == string(data) {
		return nil
	}
	// writing in place keeps permissions, and links from dotfile managers
	return os.WriteFile(file, []byte(cleaned), 0o644)
}

func withoutMarked(text string) string {
	var out strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		if !strings.HasSuffix(strings.TrimRight(line, "\n"), marker) {
			out.WriteString(line)
		}
	}
	return out.String()
}
