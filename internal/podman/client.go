package podman

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Client wraps the podman CLI. We shell out to the podman binary instead of
// using the REST API because:
//  1. Rootless podman socket detection varies across distros and versions.
//  2. The CLI is always available wherever podman is installed.
//  3. No extra dependencies are needed — just the podman binary itself.
type Client struct {
	binary string
}

// NewClient creates a new Podman client using the given binary path.
// If binary is empty, "podman" is used.
func NewClient(binary string) *Client {
	if binary == "" {
		binary = "podman"
	}
	return &Client{binary: binary}
}

// Binary returns the podman binary path.
func (c *Client) Binary() string {
	return c.binary
}

// Available checks whether the podman binary is present and runnable.
func (c *Client) Available() error {
	cmd := exec.Command(c.binary, "--version")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("podman is not available: %w (is podman installed and in PATH?)", err)
	}
	return nil
}

// Info returns diagnostic info about the podman host.
func (c *Client) Info() (string, error) {
	return c.run("info", "--format", "rootless={{.Host.Security.Rootless}} runtime={{.Host.OCIRuntime.Name}}")
}

// run executes a podman command and returns trimmed stdout.
func (c *Client) run(args ...string) (string, error) {
	cmd := exec.Command(c.binary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("podman %s: %s", strings.Join(args, " "), msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// RunAttached executes a podman command wired to the current terminal.
// Used for `exec -it` and interactive shells.
func (c *Client) RunAttached(args ...string) error {
	cmd := exec.Command(c.binary, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

// StopContainer stops a container by ID or name.
func (c *Client) StopContainer(id string) error {
	_, err := c.run("stop", id)
	return err
}

// RemoveContainer removes a container by ID or name.
func (c *Client) RemoveContainer(id string, force bool) error {
	args := []string{"rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, id)
	_, err := c.run(args...)
	return err
}
