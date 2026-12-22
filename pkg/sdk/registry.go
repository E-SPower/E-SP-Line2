package sdk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Registry errors.
var (
	ErrModuleNotFound          = errors.New("module not found")
	ErrModuleAlreadyRegistered = errors.New("module already registered")
	ErrModuleNotBound          = errors.New("module implementation not bound")
	ErrModuleNotStarted        = errors.New("module not started")
	ErrMissingDependency       = errors.New("missing module dependency")
)

// State is the lifecycle state of a registered module.
type State string

const (
	StateRegistered  State = "registered"
	StateInitialized State = "initialized"
	StateStarted     State = "started"
	StateStopped     State = "stopped"
	StateFailed      State = "failed"
)

// Descriptor is the read-only catalog view of a module used by APIs and tools.
type Descriptor struct {
	Metadata *Metadata     `json:"metadata"`
	Bound    bool          `json:"bound"`
	State    State         `json:"state"`
	Health   *HealthStatus `json:"health,omitempty"`
	Error    string        `json:"error,omitempty"`
}

type registryEntry struct {
	metadata *Metadata
	module   Module
	state    State
	health   *HealthStatus
	errMsg   string
}

// Registry owns module metadata, implementations, lifecycle state and the
// shared service registry.
type Registry struct {
	mu       sync.RWMutex
	entries  map[string]*registryEntry
	env      *Environment
	order    []string // successfully started module IDs, in start order
	starting bool
}

// NewRegistry creates an empty registry with its own environment.
func NewRegistry() *Registry {
	return NewRegistryWithEnvironment(NewEnvironment())
}

// NewRegistryWithEnvironment creates an empty registry using env.
func NewRegistryWithEnvironment(env *Environment) *Registry {
	if env == nil {
		env = NewEnvironment()
	}
	if env.Services == nil {
		env.Services = NewServiceRegistry()
	}
	if env.Logger == nil {
		env.Logger = NopLogger()
	}
	if env.Config == nil {
		env.Config = map[string]any{}
	}
	return &Registry{
		entries: map[string]*registryEntry{},
		env:     env,
	}
}

// Environment returns the registry's shared environment.
func (r *Registry) Environment() *Environment {
	return r.env
}

// LoadDir scans root for <module>/module.yaml documents, validates them and
// registers their metadata. Directories without module.yaml are ignored.
func (r *Registry) LoadDir(root string) ([]*Metadata, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read modules dir %s: %w", root, err)
	}
	var loaded []*Metadata
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		yamlPath := filepath.Join(root, entry.Name(), DefaultMetadataFile)
		if _, err := os.Stat(yamlPath); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("stat %s: %w", yamlPath, err)
		}
		meta, err := LoadMetadata(yamlPath)
		if err != nil {
			return nil, err
		}
		if err := r.RegisterMetadata(meta); err != nil {
			return nil, fmt.Errorf("%s: %w", yamlPath, err)
		}
		loaded = append(loaded, meta)
	}
	return loaded, nil
}

// RegisterMetadata validates and registers a metadata document.
func (r *Registry) RegisterMetadata(meta *Metadata) error {
	if meta == nil {
		return ValidationErrors{{Field: "metadata", Message: "metadata is nil"}}
	}
	if err := meta.Validate(); err != nil {
		return err
	}
	id := meta.Metadata.ID
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.entries[id]; exists {
		return fmt.Errorf("%w: %s", ErrModuleAlreadyRegistered, id)
	}
	r.entries[id] = &registryEntry{metadata: meta, state: StateRegistered}
	return nil
}

// Bind attaches a runnable implementation to an existing metadata entry. If
// the metadata was not loaded yet, the implementation's own metadata is used.
func (r *Registry) Bind(id string, module Module) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("module id is empty")
	}
	if module == nil {
		return errors.New("module implementation is nil")
	}
	moduleMeta := module.Metadata()
	if moduleMeta == nil {
		return fmt.Errorf("module %s returned nil metadata", id)
	}
	if moduleMeta.Metadata.ID != id {
		return fmt.Errorf("module id mismatch: binding %q but implementation reports %q", id, moduleMeta.Metadata.ID)
	}
	if err := moduleMeta.Validate(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	entry, exists := r.entries[id]
	if !exists {
		r.entries[id] = &registryEntry{
			metadata: moduleMeta,
			module:   module,
			state:    StateRegistered,
		}
		return nil
	}
	if entry.module != nil {
		return fmt.Errorf("%w: %s", ErrModuleAlreadyRegistered, id)
	}
	// YAML loaded from disk is authoritative for identity metadata; keep it
	// and only make sure it still agrees with the implementation.
	if entry.metadata.Metadata.ID != moduleMeta.Metadata.ID {
		return fmt.Errorf("module id mismatch for %s", id)
	}
	entry.module = module
	return nil
}

// Register registers a runnable module. It is shorthand for RegisterMetadata
// (when needed) followed by Bind.
func (r *Registry) Register(module Module) error {
	if module == nil {
		return errors.New("module implementation is nil")
	}
	meta := module.Metadata()
	if meta == nil {
		return errors.New("module returned nil metadata")
	}
	if err := meta.Validate(); err != nil {
		return err
	}
	id := meta.Metadata.ID
	r.mu.Lock()
	_, exists := r.entries[id]
	r.mu.Unlock()
	if !exists {
		if err := r.RegisterMetadata(meta); err != nil {
			return err
		}
	}
	return r.Bind(id, module)
}

// SetModuleConfig sets configuration overrides for one module.
func (r *Registry) SetModuleConfig(id string, cfg map[string]any) {
	r.env.SetModuleConfig(id, cfg)
}

// Get returns metadata by ID.
func (r *Registry) Get(id string) (*Metadata, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.entries[id]
	if !ok {
		return nil, false
	}
	return entry.metadata, true
}

// Module returns the bound implementation by ID.
func (r *Registry) Module(id string) (Module, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.entries[id]
	if !ok || entry.module == nil {
		return nil, false
	}
	return entry.module, true
}

// List returns descriptors for every registered module sorted by ID.
func (r *Registry) List() []*Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.descriptorsLocked(func(*registryEntry) bool { return true })
}

// Global returns descriptors for modules whose effective scope is global.
func (r *Registry) Global() []*Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.descriptorsLocked(func(e *registryEntry) bool { return e.metadata.IsGlobal() })
}

// DefaultGlobal returns descriptors for modules that are globally available by
// default. For central modules default_global defaults to true.
func (r *Registry) DefaultGlobal() []*Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.descriptorsLocked(func(e *registryEntry) bool { return e.metadata.IsDefaultGlobal() })
}

func (r *Registry) descriptorsLocked(keep func(*registryEntry) bool) []*Descriptor {
	ids := make([]string, 0, len(r.entries))
	for id, entry := range r.entries {
		if keep(entry) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := make([]*Descriptor, 0, len(ids))
	for _, id := range ids {
		entry := r.entries[id]
		var health *HealthStatus
		if entry.health != nil {
			copied := *entry.health
			health = &copied
		}
		out = append(out, &Descriptor{
			Metadata: entry.metadata,
			Bound:    entry.module != nil,
			State:    entry.state,
			Health:   health,
			Error:    entry.errMsg,
		})
	}
	return out
}

// Resolve returns the bound implementation for id.
func (r *Registry) Resolve(id string) (Module, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.entries[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrModuleNotFound, id)
	}
	if entry.module == nil {
		return nil, fmt.Errorf("%w: %s", ErrModuleNotBound, id)
	}
	return entry.module, nil
}

// sortedForStart returns registered IDs ordered by descending priority, then
// ascending ID for deterministic startup.
func (r *Registry) sortedForStart() []*registryEntry {
	entries := make([]*registryEntry, 0, len(r.entries))
	for _, entry := range r.entries {
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		pi, pj := entries[i].metadata.Spec.Priority, entries[j].metadata.Spec.Priority
		if pi != pj {
			return pi > pj
		}
		return entries[i].metadata.Metadata.ID < entries[j].metadata.Metadata.ID
	})
	return entries
}

// ValidateDependencies checks that every declared requirement exists.
func (r *Registry) ValidateDependencies() error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for id, entry := range r.entries {
		for _, dep := range entry.metadata.Spec.Requires {
			if _, ok := r.entries[dep]; !ok {
				return fmt.Errorf("%w: module %s requires %s", ErrMissingDependency, id, dep)
			}
		}
	}
	return nil
}

// StartAll initialises and starts every bound module in priority order. A
// failure rolls back already-started modules and records the failing state.
func (r *Registry) StartAll(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := r.ValidateDependencies(); err != nil {
		return err
	}

	r.mu.Lock()
	if r.starting {
		r.mu.Unlock()
		return errors.New("module startup already in progress")
	}
	r.starting = true
	toStart := make([]*registryEntry, 0)
	for _, entry := range r.sortedForStart() {
		if entry.module != nil && entry.state != StateStarted {
			toStart = append(toStart, entry)
		}
	}
	r.mu.Unlock()

	var started []*registryEntry
	rollback := func() {
		for i := len(started) - 1; i >= 0; i-- {
			entry := started[i]
			id := entry.metadata.Metadata.ID
			_ = entry.module.Stop(ctx)
			r.mu.Lock()
			entry.state = StateStopped
			entry.health = nil
			r.removeFromOrderLocked(id)
			r.mu.Unlock()
		}
	}

	for _, entry := range toStart {
		id := entry.metadata.Metadata.ID
		modEnv := r.env.ForModule(entry.metadata)
		if err := entry.module.Init(ctx, modEnv); err != nil {
			r.markFailed(entry, err)
			rollback()
			r.finishStart()
			return fmt.Errorf("init module %s: %w", id, err)
		}
		r.mu.Lock()
		entry.state = StateInitialized
		r.mu.Unlock()
		if err := entry.module.Start(ctx); err != nil {
			r.markFailed(entry, err)
			rollback()
			r.finishStart()
			return fmt.Errorf("start module %s: %w", id, err)
		}
		r.mu.Lock()
		entry.state = StateStarted
		entry.errMsg = ""
		health := entry.module.Health(ctx)
		entry.health = &health
		r.order = append(r.order, id)
		r.mu.Unlock()
		started = append(started, entry)
	}
	r.finishStart()
	return nil
}

func (r *Registry) markFailed(entry *registryEntry, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry.state = StateFailed
	entry.errMsg = err.Error()
	entry.health = &HealthStatus{Status: HealthUnhealthy, Message: err.Error()}
}

func (r *Registry) finishStart() {
	r.mu.Lock()
	r.starting = false
	r.mu.Unlock()
}

func (r *Registry) removeFromOrderLocked(id string) {
	for i, existing := range r.order {
		if existing == id {
			r.order = append(r.order[:i], r.order[i+1:]...)
			return
		}
	}
}

// StopAll stops every started module in reverse start order.
func (r *Registry) StopAll(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.Lock()
	order := append([]string(nil), r.order...)
	r.order = nil
	r.mu.Unlock()

	var errs []error
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		r.mu.RLock()
		entry := r.entries[id]
		r.mu.RUnlock()
		if entry == nil || entry.module == nil {
			continue
		}
		if err := entry.module.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("stop module %s: %w", id, err))
		}
		r.mu.Lock()
		entry.state = StateStopped
		entry.health = nil
		r.mu.Unlock()
	}
	return errors.Join(errs...)
}

// Health refreshes and returns the health of every bound module.
func (r *Registry) Health(ctx context.Context) map[string]HealthStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.RLock()
	ids := make([]string, 0, len(r.entries))
	for id, entry := range r.entries {
		if entry.module != nil {
			ids = append(ids, id)
		}
	}
	r.mu.RUnlock()

	out := make(map[string]HealthStatus, len(ids))
	for _, id := range ids {
		mod, _ := r.Module(id)
		if mod == nil {
			continue
		}
		status := mod.Health(ctx)
		r.mu.Lock()
		if entry := r.entries[id]; entry != nil {
			entry.health = &status
		}
		r.mu.Unlock()
		out[id] = status
	}
	return out
}
