package sandbox

import (
	"fmt"
	"os"
	"os/exec"
)

// Exec runs a command inside a sandbox container, wiring stdio to the terminal.
func (m *Manager) Exec(name string, command []string) error {
	if len(command) == 0 {
		return fmt.Errorf("no command specified")
	}

	inst, err := m.ResolveTarget(name)
	if err != nil {
		return err
	}

	args := append([]string{"exec", inst.Container}, command...)
	cmd := exec.Command(m.config.PodmanBinary, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		return fmt.Errorf("exec failed: %w", err)
	}
	return nil
}

// Shell opens an interactive shell inside a sandbox container.
// Tries bash first, falls back to sh.
func (m *Manager) Shell(name string) error {
	inst, err := m.ResolveTarget(name)
	if err != nil {
		return err
	}

	for _, shell := range []string{"bash", "sh"} {
		args := []string{"exec", "-it", inst.Container, shell}
		cmd := exec.Command(m.config.PodmanBinary, args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("failed to open shell (tried bash and sh)")
}
