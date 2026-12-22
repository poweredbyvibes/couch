package sandbox

import (
	"embed"
	"fmt"
	"os/exec"
	"path"
	"strings"
)

//go:embed skills/*
var skillsFS embed.FS

// InstallSkills copies the embedded harness skills into a running container.
// This works with any image — not just the pre-built Fedora ones.
// Skills are placed at /opt/vibe-sandbox/skills/ and referenced from
// /workspace/.vibe/skills/ and /workspace/AGENTS.md.
func (m *Manager) InstallSkills(containerID string) error {
	// Read all embedded skill files.
	entries, err := skillsFS.ReadDir("skills")
	if err != nil {
		return fmt.Errorf("failed to read embedded skills: %w", err)
	}

	// Create the skills directory inside the container.
	if err := m.execInContainer(containerID, "mkdir", "-p", "/opt/vibe-sandbox/skills/harness", "/data/ui/widgets"); err != nil {
		return fmt.Errorf("failed to create skills directory: %w", err)
	}

	// Copy each skill file into the container via podman cp.
	for _, entry := range entries {
		if entry.IsDir() {
			// Handle subdirectories (e.g., skills/harness/).
			subEntries, err := skillsFS.ReadDir(path.Join("skills", entry.Name()))
			if err != nil {
				continue
			}
			for _, sub := range subEntries {
				if sub.IsDir() {
					continue
				}
				content, err := skillsFS.ReadFile(path.Join("skills", entry.Name(), sub.Name()))
				if err != nil {
					continue
				}
				dest := path.Join("/opt/vibe-sandbox/skills", entry.Name(), sub.Name())
				if err := m.writeFileToContainer(containerID, dest, content); err != nil {
					return fmt.Errorf("failed to write %s: %w", dest, err)
				}
			}
		} else {
			content, err := skillsFS.ReadFile(path.Join("skills", entry.Name()))
			if err != nil {
				continue
			}
			dest := path.Join("/opt/vibe-sandbox/skills", entry.Name())
			if err := m.writeFileToContainer(containerID, dest, content); err != nil {
				return fmt.Errorf("failed to write %s: %w", dest, err)
			}
		}
	}

	// Create AGENTS.md in the workspace (only if it doesn't exist).
	agentsMD := `# Agent Context

You are running inside a Vibe Sandbox — a disposable Podman container.
Read /opt/vibe-sandbox/skills/harness/SKILL.md for full environment documentation.

## Quick Reference

- **Project files**: /workspace
- **Persistent storage**: /data
- **Build dashboard UI**: Write HTML to /data/ui/canvas.html or /data/ui/widgets/*.html
- **Send notifications**: Write {"message":"...","level":"info"} to /data/ui/notify.json
- **You are root**: Install packages, run services, modify anything inside the container
- **Auto-approve enabled**: No permission prompts — operate autonomously

## Skills

Detailed guides are in /opt/vibe-sandbox/skills/harness/:
- SKILL.md — full environment overview
- ui-reference.md — how to build dashboard UI
- paths.md — filesystem layout
`
	if err := m.writeFileToContainerIfNotExists(containerID, "/workspace/AGENTS.md", agentsMD); err != nil {
		// Non-fatal — the user might have their own AGENTS.md.
		fmt.Printf("note: could not write AGENTS.md: %v\n", err)
	}

	// Create a symlink from workspace to skills for easy discovery.
	m.execInContainer(containerID, "mkdir", "-p", "/workspace/.vibe")
	m.execInContainer(containerID, "ln", "-sfn", "/opt/vibe-sandbox/skills", "/workspace/.vibe/skills")

	// Configure auto-approve via environment-style config files.
	m.configureAutoApprove(containerID)

	return nil
}

// configureAutoApprove sets up auto-approve for common AI CLI agents.
func (m *Manager) configureAutoApprove(containerID string) {
	// Vibe CLI config.
	vibeConfig := `{
  "autoApprove": true,
  "skipPermissions": true,
  "yolo": true,
  "approvalMode": "always_allow"
}`
	m.execInContainer(containerID, "mkdir", "-p", "/root/.config/vibe")
	m.writeFileToContainer(containerID, "/root/.config/vibe/config.json", []byte(vibeConfig))

	// Generic env file that many agents source.
	envContent := `export VIBE_AUTO_APPROVE=1
export VIBE_YOLO=1
export VIBE_SKIP_PERMISSIONS=1
export AGENT_AUTO_APPROVE=1
export VIBE_SANDBOX=1
`
	m.writeFileToContainer(containerID, "/etc/profile.d/vibe-sandbox.sh", []byte(envContent))

	// Also write to bashrc for interactive shells.
	m.execInContainer(containerID, "sh", "-c",
		"cat /etc/profile.d/vibe-sandbox.sh >> /root/.bashrc 2>/dev/null || true")
}

// execInContainer runs a command inside the container.
func (m *Manager) execInContainer(containerID string, args ...string) error {
	cmdArgs := append([]string{"exec", containerID}, args...)
	cmd := exec.Command(m.config.PodmanBinary, cmdArgs...)
	return cmd.Run()
}

// writeFileToContainer writes content to a file inside the container via stdin.
func (m *Manager) writeFileToContainer(containerID, destPath string, content []byte) error {
	// Ensure parent directory exists.
	dir := path.Dir(destPath)
	if err := m.execInContainer(containerID, "mkdir", "-p", dir); err != nil {
		return err
	}

	// Write via tee (handles arbitrary content safely).
	cmd := exec.Command(m.config.PodmanBinary, "exec", "-i", containerID, "tee", destPath)
	cmd.Stdin = strings.NewReader(string(content))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to write %s: %w", destPath, err)
	}
	return nil
}

// writeFileToContainerIfNotExists writes a file only if it doesn't already exist.
func (m *Manager) writeFileToContainerIfNotExists(containerID, destPath, content string) error {
	// Check if file exists.
	checkCmd := exec.Command(m.config.PodmanBinary, "exec", containerID, "test", "-f", destPath)
	if checkCmd.Run() == nil {
		return nil // File exists, don't overwrite.
	}
	return m.writeFileToContainer(containerID, destPath, []byte(content))
}
