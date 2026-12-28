package versions

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const latestRelease = "https://api.github.com/repos/jdx/mise/releases/latest"

type release struct {
	Tag    string  `json:"tag_name"`
	Assets []asset `json:"assets"`
}

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"` // "sha256:..."
	Size   int64  `json:"size"`
}

// Install downloads mise to ~/.local/bin, no sudo needed.
// progress is called with the percent that is done.
func Install(ctx context.Context, stateDir string, progress func(int)) (*Manager, error) {
	var latest release
	if err := getJSON(ctx, latestRelease, &latest); err != nil {
		return nil, fmt.Errorf("find the latest mise: %w", err)
	}
	file, err := latest.pick(runtime.GOOS, runtime.GOARCH, isMusl())
	if err != nil {
		return nil, err
	}

	path, err := binPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// a fixed name next to the target, so a cut off download is overwritten next time
	temp := path + ".uma-download"
	defer os.Remove(temp)
	if err := download(ctx, file, temp, progress); err != nil {
		return nil, err
	}
	// note first, so uninstall knows about the file even after a crash
	if err := os.WriteFile(noteFile(stateDir), []byte(path), 0o600); err != nil {
		return nil, err
	}
	return &Manager{path: path}, os.Rename(temp, path)
}

// pick finds the file for this system, like mise-v2026.12.21-linux-x64.tar.gz
func (r release) pick(goos, goarch string, musl bool) (asset, error) {
	system := map[string]string{"linux": "linux", "darwin": "macos"}[goos]
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[goarch]
	if system == "" || arch == "" {
		return asset{}, fmt.Errorf("uma versions does not support %s/%s", goos, goarch)
	}
	name := "mise-" + r.Tag + "-" + system + "-" + arch
	if musl {
		name += "-musl"
	}
	for _, a := range r.Assets {
		if a.Name == name+".tar.gz" {
			if !strings.HasPrefix(a.Digest, "sha256:") {
				return asset{}, errors.New("the mise release has no checksum, not installing it")
			}
			return a, nil
		}
	}
	return asset{}, fmt.Errorf("the mise release has no file for %s/%s", goos, goarch)
}

// isMusl is true on Alpine, which has a different C library
func isMusl() bool {
	found, _ := filepath.Glob("/lib/ld-musl-*")
	return len(found) > 0
}

// download unpacks the program to target and checks the checksum
func download(ctx context.Context, file asset, target string, progress func(int)) error {
	resp, err := get(ctx, file.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	hash := sha256.New()
	counter := &percent{total: file.Size, report: progress}
	body := io.TeeReader(resp.Body, io.MultiWriter(hash, counter))
	if err := unpack(body, target); err != nil {
		return fmt.Errorf("unpack mise: %w", err)
	}
	// the checksum covers the whole file, so read what is left
	if _, err := io.Copy(io.Discard, body); err != nil {
		return err
	}
	if got := "sha256:" + hex.EncodeToString(hash.Sum(nil)); got != file.Digest {
		return fmt.Errorf("checksum of %s is wrong, not installing it", file.Name)
	}
	return nil
}

// unpack writes only mise/bin/mise from the archive
func unpack(body io.Reader, target string) error {
	zipped, err := gzip.NewReader(body)
	if err != nil {
		return err
	}
	archive := tar.NewReader(zipped)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return errors.New("the program is not in the archive")
		}
		if err != nil {
			return err
		}
		if header.Name != "mise/bin/mise" || header.Typeflag != tar.TypeReg {
			continue
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, archive)
		return errors.Join(err, out.Close())
	}
}

// percent counts bytes and reports each new percent
type percent struct {
	total, done int64
	last        int
	report      func(int)
}

func (p *percent) Write(data []byte) (int, error) {
	p.done += int64(len(data))
	if now := int(p.done * 100 / max(1, p.total)); now != p.last {
		p.last = now
		p.report(now)
	}
	return len(data), nil
}

func getJSON(ctx context.Context, url string, into any) error {
	resp, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(into)
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	return resp, nil
}

// noteFile exists when uma installed mise, so uninstall leaves your own copy alone
func noteFile(stateDir string) string {
	return filepath.Join(stateDir, "installed", "mise.path")
}

// InstalledByUma tells if uma may remove mise
func InstalledByUma(stateDir string) bool {
	path, err := os.ReadFile(noteFile(stateDir))
	if err != nil {
		return false
	}
	_, err = os.Stat(string(path))
	return err == nil
}

// Uninstall removes mise, every version it installed and the shell line
func Uninstall(ctx context.Context, stateDir string, log io.Writer) error {
	path, err := os.ReadFile(noteFile(stateDir))
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	m := &Manager{path: string(path)}
	if err := m.stream(ctx, home, log, "implode"); err != nil {
		return err
	}
	// implode may have removed the program already
	if err := os.Remove(m.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := removeShellLine(); err != nil {
		return err
	}
	return os.Remove(noteFile(stateDir))
}
