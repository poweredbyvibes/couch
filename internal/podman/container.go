package podman

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ContainerInfo holds the subset of `podman ps` / `podman inspect` data we care about.
type ContainerInfo struct {
	ID     string            `json:"Id"`
	Name   string            `json:"Name"`
	Image  string            `json:"ImageName"`
	Status string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

// CreateOptions holds options for creating a new sandbox container.
type CreateOptions struct {
	Name       string
	Image      string
	Workspace  string // host path to mount at /workspace
	Network    string
	Labels     map[string]string
	VolumeName string // named volume mounted at /data
}

// CreateContainer creates and starts a new detached container with the
// workspace mounted at /workspace. Returns the container ID.
func (c *Client) CreateContainer(opts CreateOptions) (string, error) {
	args := []string{
		"run", "-d",
		"--name", opts.Name,
		"--network", opts.Network,
		"--userns", "keep-id",
		"--user", "root",
		"--label", "dev.vibe.sandbox.managed=true",
	}

	for k, v := range opts.Labels {
		args = append(args, "--label", fmt.Sprintf("%s=%s", k, v))
	}

	// Mount the workspace directory at /workspace with SELinux relabel.
	if opts.Workspace != "" {
		args = append(args, "-v", fmt.Sprintf("%s:/workspace:Z", opts.Workspace))
	}

	// Attach a named volume for persistent data if requested.
	if opts.VolumeName != "" {
		args = append(args, "-v", fmt.Sprintf("%s:/data:Z", opts.VolumeName))
	}

	// Keep the container running indefinitely.
	args = append(args, opts.Image, "sleep", "infinity")

	out, err := c.run(args...)
	if err != nil {
		return "", fmt.Errorf("failed to create container: %w", err)
	}

	return strings.TrimSpace(out), nil
}

// ListSandboxes returns all containers labeled as vibe sandboxes.
func (c *Client) ListSandboxes() ([]ContainerInfo, error) {
	out, err := c.run(
		"ps", "-a",
		"--filter", "label=dev.vibe.sandbox.managed=true",
		"--format", "json",
	)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(out) == "" {
		return []ContainerInfo{}, nil
	}

	var containers []ContainerInfo
	if err := json.Unmarshal([]byte(out), &containers); err != nil {
		return nil, fmt.Errorf("failed to parse podman ps output: %w", err)
	}

	return containers, nil
}

// ContainerExists checks if a container with the given name exists.
func (c *Client) ContainerExists(name string) (bool, error) {
	out, err := c.run("ps", "-a", "--filter", fmt.Sprintf("name=^/%s$", name), "--format", "{{.Names}}")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}
