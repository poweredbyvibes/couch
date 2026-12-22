package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config holds the user configuration for vibe-sandbox.
type Config struct {
	// DefaultImage is the container image used when --image is not specified.
	DefaultImage string `yaml:"default_image"`
	// DefaultNetwork is the podman network mode (bridge, host, none, slirp4netns).
	DefaultNetwork string `yaml:"default_network"`
	// PodmanBinary is the path to the podman executable.
	PodmanBinary string `yaml:"podman_binary"`
	// LabelPrefix is the prefix for container labels used to identify sandboxes.
	LabelPrefix string `yaml:"label_prefix"`
	// AgentCommand is the command used to launch the AI agent inside the sandbox.
	AgentCommand string `yaml:"agent_command"`
	// AgentArgs are additional arguments passed to the agent command.
	AgentArgs []string `yaml:"agent_args"`
	// AutoApprove enables automatic command approval for the agent (no permission prompts).
	AutoApprove bool `yaml:"auto_approve"`
	// InstallSkills copies harness documentation into new containers.
	InstallSkills bool `yaml:"install_skills"`
}

// Default returns a Config pre-filled with sensible defaults.
func Default() *Config {
	return &Config{
		DefaultImage:   "docker.io/library/ubuntu:24.04",
		DefaultNetwork: "bridge",
		PodmanBinary:   "podman",
		LabelPrefix:    "dev.vibe.sandbox",
		AgentCommand:   "vibe",
		AgentArgs:      []string{},
		AutoApprove:    true,
		InstallSkills:  true,
	}
}

// Load reads the config from ~/.config/vibe-sandbox/config.yaml.
// If the file does not exist, defaults are returned.
func Load() (*Config, error) {
	cfg := Default()

	configDir, err := os.UserConfigDir()
	if err != nil {
		return cfg, nil
	}

	path := filepath.Join(configDir, "vibe-sandbox", "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return cfg, err
	}

	return cfg, nil
}

// Save writes the config to ~/.config/vibe-sandbox/config.yaml.
func (c *Config) Save() error {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}

	dir := filepath.Join(configDir, "vibe-sandbox")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, "config.yaml"), data, 0o644)
}
