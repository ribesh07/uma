package versions

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNewestFirstDropsPreviews(t *testing.T) {
	got := newestFirst([]string{"8.0.302+8", "3.14.1", "3.15.0a1", "temurin-21", "3.15.0", "21.0.13+9.0.LTS"})
	if want := []string{"21.0.13+9.0.LTS", "3.15.0", "3.14.1", "8.0.302+8"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInstalledSkipsMissingVersions(t *testing.T) {
	got, err := parseInstalled(`{"node":[{"version":"22.1.0","installed":false},{"version":"24.1.0","installed":true,"active":true}]}`)
	if err != nil || len(got["node"]) != 1 || got["node"][0].Version != "24.1.0" {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestPickFindsTheRightFile(t *testing.T) {
	r := release{Tag: "v1", Assets: []asset{
		{Name: "mise-v1-linux-x64.tar.gz", Digest: "sha256:a"},
		{Name: "mise-v1-linux-x64-musl.tar.gz", Digest: "sha256:b"},
		{Name: "mise-v1-macos-arm64.tar.gz"},
	}}
	if a, err := r.pick("linux", "amd64", true); err != nil || a.Digest != "sha256:b" {
		t.Errorf("musl: %+v, %v", a, err)
	}
	if _, err := r.pick("darwin", "arm64", false); err == nil {
		t.Error("a file without checksum was accepted")
	}
	if _, err := r.pick("windows", "amd64", false); err == nil {
		t.Error("windows was accepted")
	}
}

func TestDownloadChecksTheChecksum(t *testing.T) {
	var archive bytes.Buffer
	zipped := gzip.NewWriter(&archive)
	files := tar.NewWriter(zipped)
	for name, text := range map[string]string{"mise/bin/mise": "program", "mise/README.md": "text"} {
		_ = files.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(text))})
		_, _ = files.Write([]byte(text))
	}
	files.Close()
	zipped.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive.Bytes()) }))
	defer server.Close()

	sum := sha256.Sum256(archive.Bytes())
	file := asset{URL: server.URL, Digest: "sha256:" + hex.EncodeToString(sum[:]), Size: int64(archive.Len())}
	target, last := filepath.Join(t.TempDir(), "mise"), 0
	if err := download(t.Context(), file, target, func(p int) { last = p }); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "program" || last != 100 {
		t.Errorf("content = %q, progress = %d", data, last)
	}

	file.Digest = "sha256:0000"
	if err := download(t.Context(), file, target, func(int) {}); err == nil {
		t.Error("a wrong checksum was accepted")
	}
}

func TestShellLineIsAddedAndRemovedCleanly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/bash")
	file, line, err := (&Manager{path: "/x/mise"}).ShellSetup()
	if err != nil {
		t.Fatal(err)
	}
	original := "# mine\nexport A=1 # added by me"
	if err := os.WriteFile(file, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AddShellLine(file, line); err != nil || !HasShellLine(file, line) {
		t.Fatalf("line was not added: %v", err)
	}
	if err := removeShellLine(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != original+"\n" {
		t.Errorf("file = %q, want the original", data)
	}
}

func TestProblemSkipsTheHints(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	text := "mise installing\nmise ERROR no such version\nmise ERROR Version: 1\nmise ERROR Run with --verbose\n"
	if err := os.WriteFile(log, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Problem(log); got != "no such version" {
		t.Errorf("got %q", got)
	}
}

func TestProblemNamesTheMissingLibrary(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	text := "mise ERROR node failed: node: error while loading shared libraries: libatomic.so.1: cannot open\n"
	if err := os.WriteFile(log, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Problem(log); !strings.HasPrefix(got, "libatomic.so.1 is missing") {
		t.Errorf("got %q", got)
	}
}
