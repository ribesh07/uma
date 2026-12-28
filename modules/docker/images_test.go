package docker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFolderName(t *testing.T) {
	for dir, want := range map[string]string{"/x/My Shop": "my-shop", "/x/jwellery.js": "jwellery-js", "/x/_api_": "api", "/": "app"} {
		if got := folderName(dir); got != want {
			t.Errorf("folderName(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestCheckImage(t *testing.T) {
	for image, good := range map[string]bool{
		"app": true, "me/app:1.0": true, "localhost:5000/app:RC-1": true,
		"": false, "--help": false, "My/App": false, "a b": false, "app:": false,
	} {
		if (checkImage(image) == nil) != good {
			t.Errorf("checkImage(%q) = %v", image, checkImage(image))
		}
	}
}

func TestEnvInImage(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if envInImage(dir) {
		t.Error("there is no .env yet")
	}
	write(".env", "A=1")
	write(".dockerignore", "node_modules\n!.env\n")
	if !envInImage(dir) {
		t.Error(".env is not ignored, there must be a warning")
	}
	write(".dockerignore", "node_modules\n.env\n")
	if envInImage(dir) {
		t.Error(".env is ignored")
	}
}

func TestRemember(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	remember("/a", "me/a:1")
	remember("/b", "me/b:1")
	remember("/a", "me/a:2")
	if got := remembered(); got["/a"] != "me/a:2" || got["/b"] != "me/b:1" {
		t.Errorf("got %v", got)
	}
}
