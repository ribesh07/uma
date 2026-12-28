package docker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
)

// Hub is where images go when their name has no other registry
const Hub = "docker.io"

// ErrDenied means that the registry wants a login, or another account
var ErrDenied = errors.New("the registry refused the push")

// Registry returns the server in an image name, like "ghcr.io" in ghcr.io/me/app
func Registry(image string) string {
	first, _, more := strings.Cut(image, "/")
	if more && (strings.ContainsAny(first, ".:") || first == "localhost") {
		return first
	}
	return Hub
}

// WithOwner adds the Docker Hub user when the name has none: app -> me/app
func WithOwner(image, user string) string {
	if strings.Contains(image, "/") {
		return image
	}
	return user + "/" + image
}

// SplitTag cuts me/app:1.0 into me/app and 1.0
func SplitTag(image string) (name, tag string) {
	at := strings.LastIndex(image, ":")
	// in localhost:5000/app the colon belongs to the server
	if at < 0 || strings.Contains(image[at:], "/") {
		return image, ""
	}
	return image[:at], image[at+1:]
}

var username = regexp.MustCompile(`(?m)^\s*Username: (\S+)`)

// HubUser returns the Docker Hub user that is logged in, or ""
func (c *Client) HubUser(ctx context.Context) (string, error) {
	out, err := c.Output(ctx, "info")
	if err != nil {
		return "", err
	}
	if found := username.FindStringSubmatch(out); found != nil {
		return found[1], nil
	}
	return "", nil
}

// Login lets docker ask for the password, uma never sees it
func (c *Client) Login(ctx context.Context, registry string) error {
	args := []string{"login"}
	if registry != Hub {
		args = append(args, registry)
	}
	return c.attached(ctx, os.Stderr, args...)
}

// Build makes an image from a folder. An empty file means its Dockerfile.
func (c *Client) Build(ctx context.Context, dir, file, image string) error {
	args := []string{"build", "--tag", image}
	if file != "" {
		args = append(args, "--file", file)
	}
	return c.attached(ctx, os.Stderr, append(args, dir)...)
}

// HasImage tells if the image is on this machine
func (c *Client) HasImage(ctx context.Context, image string) bool {
	_, err := c.Output(ctx, "image", "inspect", "--format", "{{.Id}}", image)
	return err == nil
}

// Tag gives an image a second name
func (c *Client) Tag(ctx context.Context, image, name string) error {
	_, err := c.Output(ctx, "tag", image, name)
	return err
}

var denied = regexp.MustCompile(`(?i)denied|unauthorized|authentication required|no basic auth`)

// Push uploads an image and returns ErrDenied when a login could help
func (c *Client) Push(ctx context.Context, image string) error {
	var problem bytes.Buffer
	err := c.attached(ctx, io.MultiWriter(os.Stderr, &problem), "push", image)
	if err != nil && denied.Match(problem.Bytes()) {
		return ErrDenied
	}
	return err
}

// attached runs docker in this terminal, so progress and questions work
func (c *Client) attached(ctx context.Context, stderr io.Writer, args ...string) error {
	cmd := c.Command(ctx, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, stderr
	return cmd.Run()
}
