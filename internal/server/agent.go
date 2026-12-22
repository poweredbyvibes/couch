package server

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

// ansiPattern matches ANSI escape sequences for stripping terminal formatting.
var ansiPattern = regexp.MustCompile(`[\x1b\x9b][[()#;?]*(?:[0-9]{1,4}(?:;[0-9]{0,4})*)?[0-9A-ORZcf-nqry=><]`)

// stripANSI removes ANSI escape codes from a string.
func stripANSI(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
}

// agentMsg is a message exchanged over the agent WebSocket.
type agentMsg struct {
	Type string `json:"type"` // "input", "output", "exit", "error"
	Data string `json:"data"`
	Code int    `json:"code"`
}

// handleAgent upgrades to a WebSocket and streams an interactive AI agent session.
// Unlike the raw terminal, output is ANSI-stripped for chat-style rendering.
func (s *Server) handleAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	agentCmd := s.manager.AgentCommand()
	// Wrap in a shell that searches common install locations for the agent binary.
	// Vibe CLI via uv installs to ~/.local/share/uv/tools/<pkg>/bin/ and symlinks
	// to ~/.local/bin/. Search both patterns plus standard locations.
	agentCmdStr := strings.Join(agentCmd, " ")
	agentBase := agentCmd[0]
	shellCmd := fmt.Sprintf(
		`export PATH="$HOME/.local/bin:/workspace/.local/bin:/root/.local/bin:/usr/local/bin:$PATH"
for p in "$HOME/.local/bin" "/workspace/.local/bin" "/root/.local/bin" "/usr/local/bin" "/usr/bin" "$HOME/.local/share/uv/tools/mistral-vibe/bin" /root/.local/share/uv/tools/*/bin; do
    if [ -x "$p/%s" ]; then
        export PATH="$p:$PATH"
        break
    fi
done
exec %s`,
		agentBase, agentCmdStr,
	)
	args := []string{"exec", "-it", inst.Container, "bash", "-c", shellCmd}
	cmd := exec.Command(s.manager.PodmanBinary(), args...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		writeAgentError(conn, fmt.Sprintf("stdin pipe: %v", err))
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		writeAgentError(conn, fmt.Sprintf("stdout pipe: %v", err))
		return
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		writeAgentError(conn, fmt.Sprintf("failed to start agent %q: %v (is it installed in the container?)", strings.Join(agentCmd, " "), err))
		return
	}

	var writeMu sync.Mutex
	writeJSON := func(v any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		conn.WriteJSON(v)
	}

	// Goroutine: agent stdout -> websocket (ANSI-stripped)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				clean := stripANSI(string(buf[:n]))
				if clean != "" {
					writeJSON(agentMsg{Type: "output", Data: clean})
				}
			}
			if err != nil {
				if err != io.EOF {
					writeJSON(agentMsg{Type: "output", Data: fmt.Sprintf("\n[stream error: %v]", err)})
				}
				break
			}
		}
	}()

	// Main loop: websocket -> agent stdin
	for {
		var msg agentMsg
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		if msg.Type == "input" {
			stdin.Write([]byte(msg.Data))
		}
	}

	stdin.Close()
	cmd.Wait()
	writeJSON(agentMsg{Type: "exit", Code: cmd.ProcessState.ExitCode()})
}

func writeAgentError(conn *websocket.Conn, msg string) {
	conn.WriteJSON(agentMsg{Type: "error", Data: msg})
	conn.WriteJSON(agentMsg{Type: "exit", Code: 1})
}
