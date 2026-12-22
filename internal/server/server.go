package server

import (
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"

	"vibe-sandbox/internal/sandbox"
)

//go:embed static/*
var staticFiles embed.FS

// Server wraps the HTTP server for the sandbox dashboard.
type Server struct {
	manager *sandbox.Manager
	mux     *http.ServeMux
	addr    string
}

// New creates a new dashboard server bound to localhost.
func New(mgr *sandbox.Manager, port int) *Server {
	s := &Server{
		manager: mgr,
		mux:     http.NewServeMux(),
		addr:    fmt.Sprintf("127.0.0.1:%d", port),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	// REST API
	s.mux.HandleFunc("GET /api/sandboxes", s.handleList)
	s.mux.HandleFunc("POST /api/sandboxes", s.handleCreate)
	s.mux.HandleFunc("GET /api/sandboxes/{name}", s.handleGet)
	s.mux.HandleFunc("DELETE /api/sandboxes/{name}", s.handleDestroy)
	s.mux.HandleFunc("POST /api/sandboxes/{name}/exec", s.handleExec)
	s.mux.HandleFunc("GET /api/sandboxes/{name}/terminal", s.handleTerminal)
	s.mux.HandleFunc("GET /api/sandboxes/{name}/agent", s.handleAgent)

	// Dynamic UI — agent-generated canvas and widgets
	s.mux.HandleFunc("GET /api/sandboxes/{name}/ui/canvas", s.handleGetCanvas)
	s.mux.HandleFunc("GET /api/sandboxes/{name}/ui/widgets", s.handleListWidgets)
	s.mux.HandleFunc("GET /api/sandboxes/{name}/ui/widgets/{widget}", s.handleGetWidget)
	s.mux.HandleFunc("GET /api/sandboxes/{name}/ui/notify", s.handleUINotify)

	// Static frontend
	staticFS, _ := fs.Sub(staticFiles, "static")
	s.mux.Handle("GET /", http.FileServer(http.FS(staticFS)))
}

// Start begins serving. Blocks until the server stops.
func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("failed to bind %s: %w (is the port already in use?)", s.addr, err)
	}
	fmt.Printf("Sandbox dashboard listening on http://%s\n", s.addr)
	fmt.Println("Press Ctrl+C to stop.")
	return http.Serve(listener, s.mux)
}

// Addr returns the listen address.
func (s *Server) Addr() string {
	return s.addr
}
