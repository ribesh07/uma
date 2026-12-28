package versions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/ribesh07/uma/internal/system"
)

// ErrNotReady means the version manager was not set up yet
var ErrNotReady = errors.New("the version manager is not set up, run: uma versions setup")

// Language is something uma can switch versions of
type Language struct {
	ID     string
	Name   string
	Others map[string]string // other managers: folder in home -> name
}

// Languages is the list in the menu. Add new ones here, by their mise name.
var Languages = []Language{
	{ID: "node", Name: "Node.js", Others: map[string]string{".nvm": "nvm", ".volta": "volta", ".fnm": "fnm"}},
	{ID: "python", Name: "Python", Others: map[string]string{".pyenv": "pyenv"}},
	{ID: "go", Name: "Go", Others: map[string]string{".goenv": "goenv", ".gvm": "gvm"}},
	{ID: "java", Name: "Java", Others: map[string]string{".sdkman": "sdkman"}},
}

// FindLanguage returns the language with this id
func FindLanguage(id string) (Language, error) {
	var ids []string
	for _, l := range Languages {
		if l.ID == id {
			return l, nil
		}
		ids = append(ids, l.ID)
	}
	return Language{}, fmt.Errorf("unknown language %q, choose from: %s", id, strings.Join(ids, ", "))
}

// OtherManager names another version manager on this machine, or ""
func (l Language) OtherManager() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for folder, name := range l.Others {
		if _, err := os.Stat(filepath.Join(home, folder)); err == nil {
			return name
		}
	}
	return ""
}

// Version is one installed version
type Version struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
}

// Manager runs mise, the program that does the real work
type Manager struct {
	path string
}

// Find looks for mise in PATH, then where uma puts it
func Find() (*Manager, error) {
	if path, err := exec.LookPath("mise"); err == nil {
		return &Manager{path: path}, nil
	}
	path, err := binPath()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		return nil, ErrNotReady
	}
	return &Manager{path: path}, nil
}

func binPath() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", "mise"), err
}

// muslEnv selects ready made builds on Alpine, compiling there needs many extra tools
var muslEnv = []string{
	"MISE_NODE_COMPILE=0", "MISE_NODE_FLAVOR=musl",
	"MISE_NODE_MIRROR_URL=https://unofficial-builds.nodejs.org/download/release/",
	"MISE_PYTHON_COMPILE=0",
}

// command builds a mise command that never asks questions
func (m *Manager) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, m.path, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "MISE_YES=1", "NO_COLOR=1")
	if isMusl() {
		cmd.Env = append(cmd.Env, muslEnv...)
	}
	return cmd
}

// output runs mise in the home folder, so project files do not matter
func (m *Manager) output(ctx context.Context, args ...string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	out, err := m.command(ctx, home, args...).Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return string(out), err
}

// Installed returns the versions of every language
func (m *Manager) Installed(ctx context.Context) (map[string][]Version, error) {
	out, err := m.output(ctx, "ls", "--json")
	if err != nil {
		return nil, err
	}
	return parseInstalled(out)
}

func parseInstalled(out string) (map[string][]Version, error) {
	all := map[string][]Version{}
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		return nil, fmt.Errorf("read mise ls: %w", err)
	}
	for id, list := range all {
		// mise also lists versions that a config wants but that are missing
		all[id] = slices.DeleteFunc(list, func(v Version) bool { return !v.Installed })
	}
	return all, nil
}

// Java has versions like 21.0.13+9.0.LTS
var stable = regexp.MustCompile(`^[0-9][0-9.+_]*(LTS)?$`)

// Available returns the stable versions to install, newest first
func (m *Manager) Available(ctx context.Context, lang string) ([]string, error) {
	out, err := m.output(ctx, "ls-remote", lang)
	if err != nil {
		return nil, err
	}
	return newestFirst(strings.Fields(out)), nil
}

func newestFirst(all []string) []string {
	var list []string
	for _, v := range all {
		if stable.MatchString(v) {
			list = append(list, v)
		}
	}
	slices.Reverse(list)
	return list
}

// Use installs a version if needed and switches to it.
// An empty dir means everywhere, otherwise only inside that folder.
func (m *Manager) Use(ctx context.Context, lang, version, dir string, log io.Writer) error {
	if isMusl() && lang == "node" && !HasNodeLibraries() {
		return errors.New("Node.js needs more packages here, run: uma install")
	}
	args := []string{"use"}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		args, dir = append(args, "--global"), home
	}
	return m.stream(ctx, dir, log, append(args, lang+"@"+version)...)
}

// Remove deletes one version, and stops using it
func (m *Manager) Remove(ctx context.Context, lang, version string, log io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	before, err := m.Installed(ctx)
	if err != nil {
		return err
	}
	if err := m.stream(ctx, home, log, "uninstall", lang+"@"+version); err != nil {
		return err
	}
	for _, v := range before[lang] {
		if v.Version == version && v.Active {
			return m.stream(ctx, home, log, "use", "--global", "--remove", lang)
		}
	}
	return nil
}

// stream is detached, so Ctrl+C does not cut a download or unpack in half
func (m *Manager) stream(ctx context.Context, dir string, log io.Writer, args ...string) error {
	cmd := m.command(ctx, dir, args...)
	cmd.Stdout, cmd.Stderr = log, log
	system.Detach(cmd)
	return cmd.Run()
}

// HasNodeLibraries checks for what the ready made Node.js builds need
func HasNodeLibraries() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	if isMusl() && !(system.HasBinary("bash") && hasLibrary("libstdc++.so.6")) {
		return false
	}
	return hasLibrary("libatomic.so.1")
}

func hasLibrary(name string) bool {
	// Debian and Ubuntu use a folder like /usr/lib/x86_64-linux-gnu
	for _, dir := range []string{"/usr/lib64", "/usr/lib", "/usr/lib/*-linux-gnu*", "/lib"} {
		if found, _ := filepath.Glob(filepath.Join(dir, name)); len(found) > 0 {
			return true
		}
	}
	return false
}

// missingLibrary is how Linux says that a program cannot start
var missingLibrary = regexp.MustCompile(`error while loading shared libraries: ([^:\s]+)`)

// Problem finds the useful line in a mise log, the last ones are only hints
func Problem(logFile string) string {
	data, _ := os.ReadFile(logFile)
	if found := missingLibrary.FindSubmatch(data); found != nil {
		return string(found[1]) + " is missing on this system, run: uma install"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if text, ok := strings.CutPrefix(line, "mise ERROR "); ok {
			return text
		}
	}
	return system.LastLine(logFile)
}

// Active tells if this terminal already uses the managed versions
func Active() bool {
	if os.Getenv("MISE_SHELL") != "" {
		return true
	}
	return slices.Contains(filepath.SplitList(os.Getenv("PATH")), shimsDir())
}

// shimsDir holds a small starter for node, python and so on
func shimsDir() string {
	if dir := os.Getenv("MISE_DATA_DIR"); dir != "" {
		return filepath.Join(dir, "shims")
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "mise", "shims")
}
