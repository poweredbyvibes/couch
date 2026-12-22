package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"

	"vibe-sandbox/internal/sandbox"
)

// API response types

type listResponse struct {
	Sandboxes []*sandboxInfo `json:"sandboxes"`
}

type sandboxInfo struct {
	Name      string `json:"name"`
	Image     string `json:"image"`
	Workspace string `json:"workspace"`
	Volume    string `json:"volume"`
	CreatedAt string `json:"created_at"`
	Status    string `json:"status"`
}

type createRequest struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type createResponse struct {
	Name      string `json:"name"`
	Image     string `json:"image"`
	Workspace string `json:"workspace"`
	Volume    string `json:"volume"`
}

type execRequest struct {
	Command []string `json:"command"`
}

type execResponse struct {
	Output   string `json:"output"`
	Error    string `json:"error,omitempty"`
	ExitCode int    `json:"exit_code"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func toSandboxInfo(inst *sandbox.Instance) *sandboxInfo {
	return &sandboxInfo{
		Name:      inst.Name,
		Image:     inst.Image,
		Workspace: inst.Workspace,
		Volume:    inst.Volume,
		CreatedAt: inst.CreatedAt.Format("2006-01-02 15:04:05"),
		Status:    "running",
	}
}

// handleList returns all active sandboxes.
func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	instances, err := s.manager.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]*sandboxInfo, len(instances))
	for i, inst := range instances {
		out[i] = toSandboxInfo(inst)
	}
	writeJSON(w, http.StatusOK, listResponse{Sandboxes: out})
}

// handleCreate creates a new sandbox.
func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	inst, err := s.manager.Init(sandbox.InitOptions{
		Name:  req.Name,
		Image: req.Image,
	})
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, createResponse{
		Name:      inst.Name,
		Image:     inst.Image,
		Workspace: inst.Workspace,
		Volume:    inst.Volume,
	})
}

// handleGet returns details about a single sandbox.
func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toSandboxInfo(inst))
}

// handleDestroy stops and removes a sandbox.
func (s *Server) handleDestroy(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.manager.Destroy(name, true); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleExec runs a command inside a sandbox and returns the output.
func (s *Server) handleExec(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	var req execRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Command) == 0 {
		writeError(w, http.StatusBadRequest, "command is required")
		return
	}

	inst, err := s.manager.ResolveTarget(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	args := append([]string{"exec", inst.Container}, req.Command...)
	cmd := exec.Command(s.manager.PodmanBinary(), args...)
	output, err := cmd.CombinedOutput()

	resp := execResponse{
		Output: string(output),
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			resp.ExitCode = exitErr.ExitCode()
			resp.Error = err.Error()
		} else {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("exec failed: %v", err))
			return
		}
	}

	writeJSON(w, http.StatusOK, resp)
}
