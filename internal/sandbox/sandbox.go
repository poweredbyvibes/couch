package sandbox

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"vibe-sandbox/internal/config"
	"vibe-sandbox/internal/podman"
)

// Manager coordinates high-level sandbox operations.
type Manager struct {
	client   *podman.Client
	config   *config.Config
	registry *Registry
}

// NewManager creates a new sandbox manager.
func NewManager(cfg *config.Config) (*Manager, error) {
	client := podman.NewClient(cfg.PodmanBinary)
	if err := client.Available(); err != nil {
		return nil, err
	}
	return &Manager{
		client:   client,
		config:   cfg,
		registry: NewRegistry(),
	}, nil
}

// InitOptions holds options for creating a new sandbox.
type InitOptions struct {
	Name  string
	Image string
}

// Init creates and starts a new sandbox from the current directory.
func (m *Manager) Init(opts InitOptions) (*Instance, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get current directory: %w", err)
	}
	workspace, err := filepath.Abs(cwd)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve absolute path: %w", err)
	}

	image := opts.Image
	if image == "" {
		image = m.config.DefaultImage
	}

	name := opts.Name
	if name == "" {
		name = generateName()
	}

	exists, err := m.client.ContainerExists(name)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf("a sandbox named %q already exists — choose a different name or destroy it first", name)
	}

	volumeName := podman.VolumeNameFor(name)
	if err := m.client.EnsureVolume(volumeName); err != nil {
		return nil, fmt.Errorf("failed to create volume: %w", err)
	}

	containerID, err := m.client.CreateContainer(podman.CreateOptions{
		Name:       name,
		Image:      image,
		Workspace:  workspace,
		Network:    m.config.DefaultNetwork,
		VolumeName: volumeName,
		Labels: map[string]string{
			"dev.vibe.sandbox.name":      name,
			"dev.vibe.sandbox.workspace": workspace,
			"dev.vibe.sandbox.volume":    volumeName,
			"dev.vibe.sandbox.created":   time.Now().Format(time.RFC3339),
		},
	})
	if err != nil {
		_ = m.client.RemoveVolume(volumeName)
		return nil, err
	}

	// Create the UI directory for agent-generated dashboard content.
	exec.Command(m.config.PodmanBinary, "exec", containerID, "mkdir", "-p", "/data/ui/widgets").Run()

	// Install harness skills and configure auto-approve.
	if m.config.InstallSkills {
		if err := m.InstallSkills(containerID); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to install skills: %v\n", err)
		}
	}

	inst := &Instance{
		Name:      name,
		Container: containerID,
		Image:     image,
		Workspace: workspace,
		Volume:    volumeName,
		CreatedAt: time.Now(),
	}
	m.registry.Register(inst)

	return inst, nil
}

// Destroy stops and removes a sandbox and its volumes.
func (m *Manager) Destroy(name string, force bool) error {
	if err := m.syncRegistry(); err != nil {
		return err
	}

	resolved, err := m.registry.ResolveName(name)
	if err != nil {
		return err
	}

	inst, _ := m.registry.Get(resolved)

	// Stop the container (ignore errors if already stopped).
	_ = m.client.StopContainer(inst.Container)

	// Remove the container.
	if err := m.client.RemoveContainer(inst.Container, force); err != nil {
		return fmt.Errorf("failed to remove container: %w", err)
	}

	// Remove the named volume.
	if inst.Volume != "" {
		if err := m.client.RemoveVolume(inst.Volume); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to remove volume %s: %v\n", inst.Volume, err)
		}
	}

	m.registry.Remove(resolved)
	return nil
}

// List returns all active sandboxes.
func (m *Manager) List() ([]*Instance, error) {
	if err := m.syncRegistry(); err != nil {
		return nil, err
	}
	return m.registry.List(), nil
}

// ResolveTarget returns the target sandbox instance for exec/shell commands.
func (m *Manager) ResolveTarget(name string) (*Instance, error) {
	if err := m.syncRegistry(); err != nil {
		return nil, err
	}
	resolved, err := m.registry.ResolveName(name)
	if err != nil {
		return nil, err
	}
	inst, _ := m.registry.Get(resolved)
	return inst, nil
}

// PodmanBinary returns the configured podman binary path.
func (m *Manager) PodmanBinary() string {
	return m.config.PodmanBinary
}

// AgentCommand returns the configured agent command and args.
func (m *Manager) AgentCommand() []string {
	cmd := []string{m.config.AgentCommand}
	args := m.config.AgentArgs

	// Add auto-approve flag if enabled (Vibe CLI: --approval-policy auto-approve).
	if m.config.AutoApprove {
		args = append(args, "--approval-policy", "auto-approve")
	}

	return append(cmd, args...)
}

// syncRegistry rebuilds the local registry from podman's actual state.
func (m *Manager) syncRegistry() error {
	containers, err := m.client.ListSandboxes()
	if err != nil {
		return fmt.Errorf("failed to list sandboxes: %w", err)
	}

	m.registry = NewRegistry()
	for _, c := range containers {
		name := c.Labels["dev.vibe.sandbox.name"]
		if name == "" {
			name = c.Name
		}
		created, _ := time.Parse(time.RFC3339, c.Labels["dev.vibe.sandbox.created"])
		m.registry.Register(&Instance{
			Name:      name,
			Container: c.ID,
			Image:     c.Image,
			Workspace: c.Labels["dev.vibe.sandbox.workspace"],
			Volume:    c.Labels["dev.vibe.sandbox.volume"],
			CreatedAt: created,
		})
	}
	return nil
}

// generateName creates a random sandbox name like "sandbox-a1b2c3".
func generateName() string {
	return fmt.Sprintf("sandbox-%s", randomSuffix(6))
}

func randomSuffix(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	randomBytes := make([]byte, n)
	if _, err := rand.Read(randomBytes); err != nil {
		// Fallback to time-based if crypto/rand fails.
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = charset[(now+int64(i))%int64(len(charset))]
		}
		return string(b)
	}
	for i := range b {
		b[i] = charset[int(randomBytes[i])%len(charset)]
	}
	return string(b)
}
