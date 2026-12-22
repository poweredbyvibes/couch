package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"path"
	"strings"
	"time"
)

// uiWidget describes a single agent-created UI widget.
type uiWidget struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	HTML     string `json:"html"`
	Modified string `json:"modified"`
}

// uiCanvasResponse returns the agent-generated canvas HTML.
type uiCanvasResponse struct {
	HTML     string `json:"html"`
	Modified string `json:"modified"`
	Exists   bool   `json:"exists"`
}

// uiNotifyRequest is sent by the agent to push a notification.
type uiNotifyRequest struct {
	Message string `json:"message"`
	Level   string `json:"level"` // info, success, warning, error
}

// readContainerFile reads a file from inside the sandbox container via podman exec.
func (s *Server) readContainerFile(containerID, filePath string) (string, error) {
	// Sanitize: prevent path traversal.
	clean := path.Clean("/" + filePath)
	if !strings.HasPrefix(clean, "/data/ui/") && clean != "/data/ui" {
		return "", fmt.Errorf("access denied: path must be under /data/ui/")
	}

	cmd := exec.Command(s.manager.PodmanBinary(), "exec", containerID, "cat", clean)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// listContainerDir lists files in a container directory.
func (s *Server) listContainerDir(containerID, dirPath string) ([]string, error) {
	clean := path.Clean("/" + dirPath)
	if !strings.HasPrefix(clean, "/data/ui/") && clean != "/data/ui" {
		return nil, fmt.Errorf("access denied: path must be under /data/ui/")
	}

	cmd := exec.Command(s.manager.PodmanBinary(), "exec", containerID, "ls", "-la", "--time-style=+%Y-%m-%dT%H:%M:%S", clean)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}
		name := fields[len(fields)-1]
		if name == "." || name == ".." {
			continue
		}
		// Only include regular files (first char of mode is `-`).
		if strings.HasPrefix(fields[0], "-") {
			files = append(files, name)
		}
	}
	return files, nil
}

// containerFileModTime returns the modification time of a file in the container.
func (s *Server) containerFileModTime(containerID, filePath string) (time.Time, error) {
	clean := path.Clean("/" + filePath)
	cmd := exec.Command(s.manager.PodmanBinary(), "exec", containerID, "stat", "-c", "%Y", clean)
	out, err := cmd.Output()
	if err != nil {
		return time.Time{}, err
	}
	var unix int64
	fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &unix)
	return time.Unix(unix, 0), nil
}

// handleGetCanvas returns the agent-generated canvas HTML.
// The agent writes to /data/ui/canvas.html inside the container.
func (s *Server) handleGetCanvas(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	html, err := s.readContainerFile(inst.Container, "/data/ui/canvas.html")
	if err != nil {
		writeJSON(w, http.StatusOK, uiCanvasResponse{Exists: false, HTML: ""})
		return
	}

	modTime, _ := s.containerFileModTime(inst.Container, "/data/ui/canvas.html")
	writeJSON(w, http.StatusOK, uiCanvasResponse{
		Exists:   true,
		HTML:     html,
		Modified: modTime.Format(time.RFC3339),
	})
}

// handleListWidgets lists agent-created widgets in /data/ui/widgets/.
func (s *Server) handleListWidgets(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	files, err := s.listContainerDir(inst.Container, "/data/ui/widgets")
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"widgets": []uiWidget{}})
		return
	}

	widgets := make([]uiWidget, 0, len(files))
	for _, f := range files {
		if !strings.HasSuffix(f, ".html") {
			continue
		}
		content, err := s.readContainerFile(inst.Container, "/data/ui/widgets/"+f)
		if err != nil {
			continue
		}
		modTime, _ := s.containerFileModTime(inst.Container, "/data/ui/widgets/"+f)
		widgets = append(widgets, uiWidget{
			ID:       strings.TrimSuffix(f, ".html"),
			Name:     strings.TrimSuffix(f, ".html"),
			HTML:     content,
			Modified: modTime.Format(time.RFC3339),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"widgets": widgets})
}

// handleGetWidget returns a single widget's HTML.
func (s *Server) handleGetWidget(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	widgetID := r.PathValue("widget")

	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	// Sanitize widget ID.
	if strings.Contains(widgetID, "/") || strings.Contains(widgetID, "..") {
		writeError(w, http.StatusBadRequest, "invalid widget ID")
		return
	}

	html, err := s.readContainerFile(inst.Container, "/data/ui/widgets/"+widgetID+".html")
	if err != nil {
		writeError(w, http.StatusNotFound, "widget not found")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}

// handleUINotify lets the agent push a notification to the dashboard.
// The agent writes a JSON file to /data/ui/notify.json; the dashboard
// polls this endpoint and displays the notification as a toast.
func (s *Server) handleUINotify(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	data, err := s.readContainerFile(inst.Container, "/data/ui/notify.json")
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"notification": nil})
		return
	}

	var notif uiNotifyRequest
	if err := json.Unmarshal([]byte(data), &notif); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"notification": nil})
		return
	}

	// Clear the notification after reading (best-effort).
	exec.Command(s.manager.PodmanBinary(), "exec", inst.Container, "rm", "-f", "/data/ui/notify.json").Run()

	writeJSON(w, http.StatusOK, map[string]any{"notification": notif})
}
