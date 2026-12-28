package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
)

// the first lines of a new file, compose ignores them
const template = "# Paste your compose file below, then save and close the editor.\n\n"

// writer asks for a name, opens the editor and checks the file.
// The menu runs it with tea.Exec, so it has the whole terminal for itself.
type writer struct {
	client   *docker.Client
	savedDir string
	name     string // empty for a new project

	// the result
	start   bool
	message string
}

// tea.Exec needs these, uma always uses its own terminal
func (*writer) SetStdin(io.Reader)  {}
func (*writer) SetStdout(io.Writer) {}
func (*writer) SetStderr(io.Writer) {}

func (w *writer) Run() error {
	isNew := w.name == ""
	if isNew {
		// ask docker now, the list in the menu can be old
		projects, err := w.client.Projects(context.Background(), w.savedDir, w.savedDir)
		if err != nil {
			return err
		}
		if !w.askName(projects) {
			w.message = "nothing was created"
			return nil
		}
	}
	p := docker.SavedProject(w.savedDir, w.name)
	if isNew {
		if err := os.MkdirAll(p.Dir(), 0o700); err != nil {
			return err
		}
		// the file can hold passwords
		if err := os.WriteFile(p.Files[0], []byte(template), 0o600); err != nil {
			return err
		}
	}

	for {
		if err := openEditor(p.Files[0]); err != nil {
			if isNew && isBlank(p.Files[0]) {
				return errors.Join(err, p.DeleteSaved())
			}
			return err
		}
		if isNew && isBlank(p.Files[0]) {
			w.message, w.name = "the file was empty, nothing was created", ""
			return p.DeleteSaved()
		}
		if w.check(p) {
			break
		}
		if !ui.Confirm("Edit it again?") {
			w.message = p.Name + " is saved but not valid yet, edit it to fix it"
			return nil
		}
	}

	w.start = ui.Confirm("Start it now?")
	w.message = p.Name + " is saved, start or update it to use this file"
	return nil
}

// askName repeats the question until the name is good, no answer cancels
func (w *writer) askName(projects []docker.Project) bool {
	lipgloss.Println(ui.Title.Render("New compose project"))
	for {
		name := ui.Ask("Name, like my-app (empty to cancel): ")
		if name == "" {
			return false
		}
		err := docker.CheckName(name)
		// a second project with this name would replace the containers of the first
		if err == nil && slices.ContainsFunc(projects, func(p docker.Project) bool { return p.Name == name }) {
			err = errors.New("there is already a project named " + name)
		}
		// the folder can also hold data that an older project left
		if _, statErr := os.Stat(filepath.Join(w.savedDir, name)); err == nil && statErr == nil {
			err = errors.New("the folder already exists: " + filepath.Join(w.savedDir, name))
		}
		if err == nil {
			w.name = name
			return true
		}
		lipgloss.Println(ui.Bad.Render("  " + err.Error()))
	}
}

// check shows if the file is valid, and asks for the values that are missing
func (w *writer) check(p docker.Project) bool {
	var asked []string
	for {
		result := w.client.CheckFile(context.Background(), p)

		var missing []string
		for _, name := range result.Missing {
			if !slices.Contains(asked, name) {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			lipgloss.Printf("\n%s\n%s\n", ui.Warn.Render("These variables have no value yet:"),
				ui.Dim.Render("Your answers are saved in .env next to the file. Enter leaves one empty.\nFor a real $ in the compose file, write $$."))
			for _, name := range missing {
				asked = append(asked, name)
				if err := p.SetEnv(name, ui.Ask("  "+name+" = ")); err != nil {
					lipgloss.Println(ui.Bad.Render("✗ " + err.Error()))
					return false
				}
			}
			continue
		}

		// write a missing env_file, but only inside the project folder
		if file := result.NoFile; file != "" && filepath.Dir(file) == p.Dir() && !slices.Contains(asked, file) {
			asked = append(asked, file)
			if ui.Confirm("The compose file needs " + filepath.Base(file) + ", write it now?") {
				if err := writeEnvFile(file); err != nil {
					lipgloss.Println(ui.Bad.Render("✗ " + err.Error()))
					return false
				}
				continue
			}
		}

		if result.Err != nil {
			lipgloss.Printf("\n%s\n%s\n\n", ui.Bad.Render("✗ Not valid"), result.Err)
			return false
		}
		lipgloss.Printf("\n%s  %s\n%s\n\n", ui.Good.Render("✓ Valid"),
			"services: "+strings.Join(result.Services, ", "), ui.Dim.Render("saved in "+p.Dir()))
		return true
	}
}

func writeEnvFile(file string) error {
	if err := os.WriteFile(file, []byte("# One NAME=value on each line.\n\n"), 0o600); err != nil {
		return err
	}
	return openEditor(file)
}

// isBlank tells if there is nothing but comments
func isBlank(file string) bool {
	data, err := os.ReadFile(file)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return false
		}
	}
	return true
}

// openEditor waits until the editor is closed
func openEditor(file string) error {
	command, err := editorCommand()
	if err != nil {
		return err
	}
	cmd := exec.Command(command[0], append(command[1:], file)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor %s: %w", command[0], err)
	}
	return nil
}

// editorCommand uses the editor the user picked, or one that is there
func editorCommand() ([]string, error) {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		// can hold options, like "code --wait"
		if command := strings.Fields(os.Getenv(name)); len(command) > 0 {
			return command, nil
		}
	}
	if runtime.GOOS == "windows" {
		return []string{"notepad"}, nil
	}
	for _, name := range []string{"nano", "vim", "vi"} {
		if system.HasBinary(name) {
			return []string{name}, nil
		}
	}
	return nil, errors.New("no editor found, install nano or set EDITOR")
}
