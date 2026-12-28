package docker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadProblems(t *testing.T) {
	text := `time="x" level=warning msg="The \"BBB\" variable is not set. Defaulting to a blank string."
error while interpolating services.db.environment.A: required variable AAA is missing a value: set me`
	check := readProblems(text, "/p")
	if !slices.Equal(check.Missing, []string{"AAA", "BBB"}) || check.Err == nil || strings.Contains(check.Err.Error(), "warning") {
		t.Errorf("variables: %+v", check)
	}
	check = readProblems("env file /p/app.env not found: stat /p/app.env: no such file or directory", "/p")
	if check.NoFile != "/p/app.env" || check.Err == nil {
		t.Errorf("env file: %+v", check)
	}
	check = readProblems("validating /p/compose.yaml: services.db.imag false schema", "/p")
	if check.Err == nil || check.Err.Error() != "validating compose.yaml: services.db.imag is not a known setting" {
		t.Errorf("typo: %v", check.Err)
	}
	if check = readProblems("", "/p"); check.Problem() != nil {
		t.Errorf("a good file has a problem: %v", check.Problem())
	}
}

func TestNames(t *testing.T) {
	for name, good := range map[string]bool{"shop": true, "my-app_2": true, "": false, "My": false, "../x": false, "-x": false, "a b": false} {
		if (CheckName(name) == nil) != good {
			t.Errorf("CheckName(%q) = %v", name, CheckName(name))
		}
	}
}

func TestSavedProjects(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"shop", "blog", "taken"} {
		p := SavedProject(dir, name)
		if err := os.MkdirAll(p.Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.Files[0], []byte("services: {}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	started := SavedProject(dir, "shop")
	started.Saved, started.New, started.Status = false, false, "running(1)"
	other := Project{Name: "taken", Files: []string{"/other/compose.yaml"}}

	got := addSaved([]Project{started, other}, dir)
	if len(got) != 3 || !got[0].Saved || got[0].New {
		t.Fatalf("a started project must appear once: %+v", got)
	}
	if got[1].Saved {
		t.Error("a project from another folder must not count as saved")
	}
	if got[2].Name != "blog" || !got[2].New {
		t.Errorf("blog = %+v", got[2])
	}
}

func TestDeleteSavedKeepsOtherFiles(t *testing.T) {
	p := SavedProject(t.TempDir(), "shop")
	data := filepath.Join(p.Dir(), "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.SetEnv("A", "1"); err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteSaved(); err == nil {
		t.Error("it must say that files are left")
	}
	if _, err := os.Stat(data); err != nil {
		t.Error("the data folder is gone")
	}
	if _, err := os.Stat(p.EnvFile()); err == nil {
		t.Error(".env is still there")
	}
	if err := (Project{Name: "x", Files: []string{"/x/compose.yaml"}}).DeleteSaved(); err == nil {
		t.Error("only projects made in uma may be deleted")
	}
}

func TestSetEnvAppends(t *testing.T) {
	p := SavedProject(t.TempDir(), "shop")
	if err := os.MkdirAll(p.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.EnvFile(), []byte("OLD=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"PLAIN", "a/b:1"}, {"EMPTY", ""}, {"MONEY", "a$b #c"}, {"MIX", `it's $5 "q"`}} {
		if err := p.SetEnv(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadFile(p.EnvFile())
	want := "OLD=1\nPLAIN=a/b:1\nEMPTY=\nMONEY='a$b #c'\nMIX=\"it's \\$5 \\\"q\\\"\"\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
