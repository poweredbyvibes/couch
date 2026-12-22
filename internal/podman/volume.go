package podman

import (
	"fmt"
	"os/exec"
	"strings"
)

// EnsureVolume creates a named volume if it does not already exist.
func (c *Client) EnsureVolume(name string) error {
	exists, err := c.VolumeExists(name)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = c.run("volume", "create", name)
	return err
}

// VolumeExists checks whether a named volume exists.
func (c *Client) VolumeExists(name string) (bool, error) {
	cmd := exec.Command(c.binary, "volume", "exists", name)
	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// RemoveVolume removes a named volume.
func (c *Client) RemoveVolume(name string) error {
	_, err := c.run("volume", "rm", "-f", name)
	if err != nil {
		return fmt.Errorf("failed to remove volume %s: %w", name, err)
	}
	return nil
}

// VolumeNameFor generates a consistent volume name for a sandbox.
func VolumeNameFor(sandboxName string) string {
	return fmt.Sprintf("vibe-sandbox-%s", strings.ReplaceAll(sandboxName, "/", "-"))
}
