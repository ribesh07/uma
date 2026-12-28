package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Projects made in uma live in one folder each: <saved>/<name>/compose.yaml and .env

var projectNames = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// CheckName allows only names that docker compose accepts
func CheckName(name string) error {
	if !projectNames.MatchString(name) {
		return errors.New("use small letters, numbers, - and _, and start with a letter or number")
	}
	return nil
}

// SavedProject is a project made in uma, its files may not exist yet
func SavedProject(savedDir, name string) Project {
	file := filepath.Join(savedDir, name, "compose.yaml")
	return Project{Name: name, Status: "not started", Files: []string{file}, New: true, Saved: true}
}

// EnvFile holds the values for the ${NAMES} in the compose file
func (p Project) EnvFile() string {
	return filepath.Join(p.Dir(), ".env")
}

// addSaved marks the projects made in uma, and adds the ones without containers
func addSaved(projects []Project, savedDir string) []Project {
	files, _ := filepath.Glob(filepath.Join(savedDir, "*", "compose.yaml"))
	for _, file := range files {
		saved := SavedProject(savedDir, filepath.Base(filepath.Dir(file)))
		at := slices.IndexFunc(projects, func(p Project) bool { return p.Name == saved.Name })
		switch {
		case at < 0:
			projects = append(projects, saved)
		case projects[at].Dir() == saved.Dir():
			projects[at].Saved = true
		}
	}
	return projects
}

// DeleteSaved deletes the compose file and .env, other files in the folder stay
func (p Project) DeleteSaved() error {
	if !p.Saved {
		return errors.New(p.Name + " was not made in uma")
	}
	for _, file := range []string{p.Files[0], p.EnvFile()} {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(p.Dir()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("deleted, but other files are still in " + p.Dir())
	}
	return nil
}

// Check is the result of reading a compose file
type Check struct {
	Services []string
	Missing  []string // variables without a value
	NoFile   string   // an env_file that does not exist
	Err      error
}

// Problem is what stops the project from starting, or nil
func (c Check) Problem() error {
	if c.Err == nil && len(c.Missing) > 0 {
		return errors.New("no value for " + strings.Join(c.Missing, ", "))
	}
	return c.Err
}

// CheckFile validates the compose file, nothing is started
func (c *Client) CheckFile(ctx context.Context, p Project) Check {
	var stdout, stderr bytes.Buffer
	cmd := c.Command(ctx, "compose", "--project-name", p.Name, "--file", p.Files[0], "config", "--format", "json")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	check := readProblems(stderr.String(), p.Dir())
	if err == nil {
		check.Err = nil // only warnings
		check.Services, check.Err = serviceNames(stdout.Bytes())
	} else if check.Err == nil {
		check.Err = err
	}
	return check
}

var (
	unsetVariable    = regexp.MustCompile(`The \\?"(\w+)\\?" variable is not set`)
	requiredVariable = regexp.MustCompile(`required variable (\w+) is missing a value`)
	missingEnvFile   = regexp.MustCompile(`(?m)^env file (.+) not found`)
)

// readProblems understands what docker compose prints
func readProblems(text, dir string) Check {
	var check Check
	for _, pattern := range []*regexp.Regexp{unsetVariable, requiredVariable} {
		for _, found := range pattern.FindAllStringSubmatch(text, -1) {
			check.Missing = append(check.Missing, found[1])
		}
	}
	slices.Sort(check.Missing)
	check.Missing = slices.Compact(check.Missing)
	if found := missingEnvFile.FindStringSubmatch(text); found != nil {
		check.NoFile = found[1]
	}

	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if line != "" && !strings.Contains(line, "level=warning") {
			lines = append(lines, line)
		}
	}
	if len(lines) > 0 {
		message := strings.ReplaceAll(strings.Join(lines, "\n"), dir+string(filepath.Separator), "")
		// docker says "services.db.imag false schema" for a wrong word
		check.Err = errors.New(strings.ReplaceAll(message, " false schema", " is not a known setting"))
	}
	return check
}

func serviceNames(config []byte) ([]string, error) {
	var file struct {
		Services map[string]json.RawMessage
	}
	if err := json.Unmarshal(config, &file); err != nil {
		return nil, fmt.Errorf("read docker compose config: %w", err)
	}
	if len(file.Services) == 0 {
		return nil, errors.New("the file has no services")
	}
	var names []string
	for name := range file.Services {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// SetEnv adds one value to the .env file, only this user can read it
func (p Project) SetEnv(name, value string) error {
	before, err := os.ReadFile(p.EnvFile())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(before) > 0 && before[len(before)-1] != '\n' {
		before = append(before, '\n')
	}
	return os.WriteFile(p.EnvFile(), append(before, name+"="+quoteEnv(value)+"\n"...), 0o600)
}

var plainEnv = regexp.MustCompile(`^[\w./:@%+,-]*$`)

// quoteEnv keeps characters like $ and # as they were typed
func quoteEnv(value string) string {
	switch {
	case plainEnv.MatchString(value):
		return value
	case !strings.Contains(value, "'"):
		return "'" + value + "'"
	default:
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(value) + `"`
	}
}
