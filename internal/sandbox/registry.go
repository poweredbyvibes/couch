package sandbox

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Instance represents a single sandbox instance tracked by the registry.
type Instance struct {
	Name      string
	Container string // container ID
	Image     string
	Workspace string // host path mounted at /workspace
	Volume    string // named volume for persistent data
	CreatedAt time.Time
}

// Registry tracks all active sandbox instances.
// In v1 this is backed by podman labels — the registry is reconstructed
// from `podman ps` on each invocation. The in-memory map is used for
// caching within a single CLI run.
type Registry struct {
	mu        sync.RWMutex
	instances map[string]*Instance
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		instances: make(map[string]*Instance),
	}
}

// Register adds a sandbox instance to the registry.
func (r *Registry) Register(inst *Instance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.instances[inst.Name] = inst
}

// Get retrieves a sandbox instance by name.
func (r *Registry) Get(name string) (*Instance, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	inst, ok := r.instances[name]
	return inst, ok
}

// Remove deletes a sandbox instance from the registry.
func (r *Registry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.instances, name)
}

// List returns all registered instances sorted by creation time (newest first).
func (r *Registry) List() []*Instance {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]*Instance, 0, len(r.instances))
	for _, inst := range r.instances {
		out = append(out, inst)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// MostRecent returns the most recently created instance, or an error if none exist.
func (r *Registry) MostRecent() (*Instance, error) {
	list := r.List()
	if len(list) == 0 {
		return nil, fmt.Errorf("no active sandboxes found — run 'sandbox init' first")
	}
	return list[0], nil
}

// ResolveName returns the target sandbox name. If name is empty, the most
// recently created sandbox is used.
func (r *Registry) ResolveName(name string) (string, error) {
	if name != "" {
		if _, ok := r.Get(name); !ok {
			return "", fmt.Errorf("sandbox %q not found — run 'sandbox list' to see active sandboxes", name)
		}
		return name, nil
	}
	inst, err := r.MostRecent()
	if err != nil {
		return "", err
	}
	return inst.Name, nil
}
