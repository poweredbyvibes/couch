package server

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"sync"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// Allow all origins since we bind to localhost only.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// terminalMsg is a message exchanged over the terminal WebSocket.
type terminalMsg struct {
	Type  string `json:"type"`  // "input", "output", "resize", "exit"
	Data  string `json:"data"`  // payload for input/output
	Cols  int    `json:"cols"`  // terminal width for resize
	Rows  int    `json:"rows"`  // terminal height for resize
	Code  int    `json:"code"`  // exit code for exit messages
}

// handleTerminal upgrades to a WebSocket and streams an interactive shell.
func (s *Server) handleTerminal(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // upgrader already wrote the error
	}
	defer conn.Close()

	// Start an interactive bash shell inside the container.
	args := []string{"exec", "-it", inst.Container, "bash"}
	cmd := exec.Command(s.manager.PodmanBinary(), args...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		writeWSError(conn, fmt.Sprintf("stdin pipe: %v", err))
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		writeWSError(conn, fmt.Sprintf("stdout pipe: %v", err))
		return
	}
	cmd.Stderr = cmd.Stdout // merge stderr into stdout

	if err := cmd.Start(); err != nil {
		writeWSError(conn, fmt.Sprintf("failed to start shell: %v", err))
		return
	}

	var writeMu sync.Mutex
	writeJSON := func(v any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		conn.WriteJSON(v)
	}

	// Goroutine: container stdout -> websocket
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				writeJSON(terminalMsg{Type: "output", Data: string(buf[:n])})
			}
			if err != nil {
				if err != io.EOF {
					writeJSON(terminalMsg{Type: "output", Data: fmt.Sprintf("\r\n[stream error: %v]", err)})
				}
				break
			}
		}
	}()

	// Main loop: websocket -> container stdin
	for {
		var msg terminalMsg
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "input":
			stdin.Write([]byte(msg.Data))
		case "resize":
			// Resize the container's TTY.
			exec.Command(s.manager.PodmanBinary(), "exec", inst.Container, "stty", "rows", fmt.Sprint(msg.Rows), "cols", fmt.Sprint(msg.Cols)).Run()
		}
	}

	stdin.Close()
	cmd.Wait()
	writeJSON(terminalMsg{Type: "exit", Code: cmd.ProcessState.ExitCode()})
}

func writeWSError(conn *websocket.Conn, msg string) {
	conn.WriteJSON(terminalMsg{Type: "output", Data: fmt.Sprintf("\r\n[error] %s\r\n", msg)})
	conn.WriteJSON(terminalMsg{Type: "exit", Code: 1})
}
