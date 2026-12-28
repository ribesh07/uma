package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/ribesh07/uma/internal/docker"
	"github.com/ribesh07/uma/internal/system"
	"github.com/ribesh07/uma/internal/ui"
	"github.com/spf13/cobra"
)

var errCancelled = errors.New("nothing was done")

func buildCommand() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:     "build [name:tag]",
		Short:   "Build an image from the Dockerfile in this folder",
		Example: "  uma docker build\n  uma docker build my-app:1.0",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := docker.Connect(cmd.Context())
			if err != nil {
				return err
			}
			return build(cmd.Context(), client, file, strings.Join(args, ""))
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "another Dockerfile")
	return cmd
}

func pushCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "push [name:tag]",
		Short:   "Push an image to Docker Hub, and log in first if needed",
		Example: "  uma docker push\n  uma docker push my-app:1.0\n  uma docker push ghcr.io/me/my-app:1.0",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := docker.Connect(cmd.Context())
			if err != nil {
				return err
			}
			return push(cmd.Context(), client, strings.Join(args, ""))
		},
	}
}

func loginCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "login [registry]",
		Short: "Log in to Docker Hub or another registry",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := docker.Connect(cmd.Context())
			if err != nil {
				return err
			}
			if len(args) == 1 && args[0] != docker.Hub {
				return login(cmd.Context(), client, args[0])
			}
			user, err := client.HubUser(cmd.Context())
			if err != nil {
				return err
			}
			if user != "" {
				fmt.Printf("Already logged in to Docker Hub as %s. To change it, run docker logout first.\n", user)
				return nil
			}
			return login(cmd.Context(), client, docker.Hub)
		},
	}
}

func login(ctx context.Context, c *docker.Client, registry string) error {
	if !ui.Interactive() {
		return fmt.Errorf("not logged in to %s, run in a terminal: uma docker login %s", registry, registry)
	}
	if err := c.Login(ctx, registry); err != nil {
		return fmt.Errorf("login to %s failed: %w", registry, err)
	}
	return nil
}

// build makes the image, and offers to push it
func build(ctx context.Context, c *docker.Client, file, image string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	check := file
	if check == "" {
		check = filepath.Join(dir, "Dockerfile")
	}
	if _, err := os.Stat(check); err != nil {
		return errors.New("there is no Dockerfile here: " + check)
	}
	asked := image == ""
	if asked {
		if image, err = askImage(ctx, c, dir); err != nil {
			return err
		}
	}
	if err := checkImage(image); err != nil {
		return err
	}

	if err := c.Build(ctx, dir, file, image); err != nil {
		return fmt.Errorf("build failed: %w", err)
	}
	remember(dir, image)
	lipgloss.Printf("\n%s %s\n", ui.Good.Render("✓ Built"), image)
	if envInImage(dir) {
		lipgloss.Println(ui.Warn.Render("Your .env file can be inside this image. Add .env to .dockerignore and build again before you push."))
	}
	// with a name on the command line it is one step, like docker build
	question := "Push it now?"
	if docker.Registry(image) == docker.Hub {
		question += " New repositories on Docker Hub are public by default."
	}
	if asked && ui.Confirm(question) {
		return push(ctx, c, image)
	}
	return nil
}

// push logs in when needed, and gives the image its Docker Hub name
func push(ctx context.Context, c *docker.Client, image string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if image == "" {
		if image, err = askImage(ctx, c, dir); err != nil {
			return err
		}
	}
	if err := checkImage(image); err != nil {
		return err
	}
	if !c.HasImage(ctx, image) {
		return fmt.Errorf("%s is not built yet, run: uma docker build %s", image, image)
	}

	registry, user := docker.Registry(image), ""
	if registry == docker.Hub {
		if user, err = c.HubUser(ctx); err != nil {
			return err
		}
		if user == "" {
			if err := login(ctx, c, registry); err != nil {
				return err
			}
			if user, err = c.HubUser(ctx); err != nil {
				return err
			}
		}
		full := docker.WithOwner(image, user)
		if full != image {
			if user == "" {
				return errors.New("docker did not say who is logged in, use the full name: <user>/" + image)
			}
			if err := c.Tag(ctx, image, full); err != nil {
				return err
			}
			image = full
		}
	}

	lipgloss.Println("Pushing " + ui.Header.Render(image))
	err = c.Push(ctx, image)
	if errors.Is(err, docker.ErrDenied) && ui.Interactive() {
		if user != "" {
			lipgloss.Println(ui.Warn.Render("You are logged in as " + user + ", maybe this account may not push to " + image + "."))
			if !ui.Confirm("Log in with another account?") {
				return err
			}
		}
		if err := login(ctx, c, registry); err != nil {
			return err
		}
		err = c.Push(ctx, image)
	}
	if errors.Is(err, docker.ErrDenied) {
		return fmt.Errorf("%w, check the name and run: uma docker login %s", err, registry)
	}
	if err != nil {
		return fmt.Errorf("push failed: %w", err)
	}
	remember(dir, image)
	lipgloss.Printf("\n%s %s\n", ui.Good.Render("✓ Pushed"), image)
	return nil
}

// askImage asks for the name and the tag, enter takes the suggestion
func askImage(ctx context.Context, c *docker.Client, dir string) (string, error) {
	if !ui.Interactive() {
		return "", errors.New("name the image, like: my-app:1.0")
	}
	image := remembered()[dir]
	if image == "" {
		image = folderName(dir)
		// without a login the owner is added later
		if user, err := c.HubUser(ctx); err == nil && user != "" {
			image = docker.WithOwner(image, user)
		}
	}
	name, tag := docker.SplitTag(image)
	if tag == "" {
		tag = "latest"
	}

	switch answer := ui.Ask("Image name, q to cancel [" + name + "]: "); answer {
	case "":
	case "q":
		return "", errCancelled
	default:
		var typed string
		if name, typed = docker.SplitTag(answer); typed != "" {
			return answer, nil
		}
	}
	switch answer := ui.Ask("Tag, q to cancel [" + tag + "]: "); answer {
	case "":
	case "q":
		return "", errCancelled
	default:
		tag = answer
	}
	return name + ":" + tag, nil
}

var (
	imageName = regexp.MustCompile(`^[a-z0-9]([a-z0-9._:/-]*[a-z0-9])?(:[A-Za-z0-9_][A-Za-z0-9_.-]*)?$`)
	notInName = regexp.MustCompile(`[^a-z0-9]+`)
)

// checkImage explains the rules better than "invalid reference format"
func checkImage(image string) error {
	if !imageName.MatchString(image) {
		return fmt.Errorf("%q is not a good image name, use small letters and a tag, like my-app:1.0", image)
	}
	return nil
}

// folderName turns "My Shop" into my-shop
func folderName(dir string) string {
	name := strings.Trim(notInName.ReplaceAllString(strings.ToLower(filepath.Base(dir)), "-"), "-")
	if name == "" {
		return "app"
	}
	return name
}

// envInImage tells if a .env file is not left out of the build
func envInImage(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, ".env")); err != nil {
		return false
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".dockerignore"))
	ignores := []string{".env", "/.env", ".env*", "*.env", "**/.env", "**/.env*", "**/*.env", ".*", "*", "**"}
	for _, line := range strings.Split(string(data), "\n") {
		if slices.Contains(ignores, strings.TrimSpace(line)) {
			return false
		}
	}
	return true
}

// remembered is the last image name of every folder
func remembered() map[string]string {
	images := map[string]string{}
	if file, err := imagesFile(); err == nil {
		if data, err := os.ReadFile(file); err == nil {
			_ = json.Unmarshal(data, &images)
		}
	}
	return images
}

// remember is only for the next suggestion, so a failure does not matter
func remember(dir, image string) {
	file, err := imagesFile()
	if err != nil {
		return
	}
	images := remembered()
	images[dir] = image
	if data, err := json.MarshalIndent(images, "", "  "); err == nil {
		_ = os.WriteFile(file, data, 0o600)
	}
}

func imagesFile() (string, error) {
	dir, err := system.StateDir()
	return filepath.Join(dir, "images.json"), err
}

// job lets the menu run build or push with the whole terminal, through tea.Exec
type job struct{ do func() error }

func (job) SetStdin(io.Reader)  {}
func (job) SetStdout(io.Writer) {}
func (job) SetStderr(io.Writer) {}

func (j job) Run() error {
	err := j.do()
	if errors.Is(err, errCancelled) {
		return err
	}
	if err != nil {
		lipgloss.Println(ui.Bad.Render("✗ " + err.Error()))
	}
	// the menu covers the output, so wait
	ui.Ask("\nPress enter to go back to the menu ")
	return err
}
