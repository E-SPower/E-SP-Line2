package sdk

import (
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// ErrServiceNotFound is returned when a module asks for a service that no
// module has provided.
var ErrServiceNotFound = errors.New("module service not found")

// Logger is the minimal logging contract exposed to modules.
type Logger interface {
	Debugf(format string, args ...any)
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}

type nopLogger struct{}

func (nopLogger) Debugf(string, ...any) {}
func (nopLogger) Infof(string, ...any)  {}
func (nopLogger) Warnf(string, ...any)  {}
func (nopLogger) Errorf(string, ...any) {}

// NopLogger discards all log output.
func NopLogger() Logger { return nopLogger{} }

// SlogLogger adapts a standard library slog.Logger to the SDK Logger contract.
func SlogLogger(l *slog.Logger) Logger {
	if l == nil {
		return NopLogger()
	}
	return slogLogger{l: l}
}

type slogLogger struct{ l *slog.Logger }

func (s slogLogger) Debugf(format string, args ...any) { s.l.Debug(sprintf(format, args...)) }
func (s slogLogger) Infof(format string, args ...any)  { s.l.Info(sprintf(format, args...)) }
func (s slogLogger) Warnf(format string, args ...any)  { s.l.Warn(sprintf(format, args...)) }
func (s slogLogger) Errorf(format string, args ...any) { s.l.Error(sprintf(format, args...)) }

func sprintf(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return strings.TrimSuffix(strings.TrimSpace(fmt.Sprintf(format, args...)), "\n")
}

// ServiceRegistry is a thread-safe, name-addressed registry shared by all
// modules through Environment.Services. Central modules provide shared
// services (for example the central database) and other modules resolve them.
type ServiceRegistry struct {
	mu       sync.RWMutex
	services map[string]any
}

// NewServiceRegistry creates an empty service registry.
func NewServiceRegistry() *ServiceRegistry {
	return &ServiceRegistry{services: map[string]any{}}
}

// Provide registers a service and fails if the name is already taken. Modules
// should use Provide so duplicate providers are caught early.
func (r *ServiceRegistry) Provide(name string, service any) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("service name is empty")
	}
	if service == nil {
		return errors.New("service " + name + " is nil")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.services[name]; exists {
		return errors.New("service already provided: " + name)
	}
	r.services[name] = service
	return nil
}

// Set registers or replaces a service.
func (r *ServiceRegistry) Set(name string, service any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if service == nil {
		delete(r.services, name)
		return
	}
	r.services[name] = service
}

// Get returns a registered service.
func (r *ServiceRegistry) Get(name string) (any, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	service, ok := r.services[name]
	return service, ok
}

// MustGet returns a registered service or panics.
func (r *ServiceRegistry) MustGet(name string) any {
	service, ok := r.Get(name)
	if !ok {
		panic("module service not found: " + name)
	}
	return service
}

// Has reports whether a service is registered.
func (r *ServiceRegistry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.services[name]
	return ok
}

// Remove deletes a service.
func (r *ServiceRegistry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.services, name)
}

// Names returns the registered service names in sorted order.
func (r *ServiceRegistry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.services))
	for name := range r.services {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Environment is the runtime context passed to a module's lifecycle methods.
// Each module receives a per-module copy whose Config is the schema defaults
// overlaid with host overrides, while Services is shared across all modules.
type Environment struct {
	Config   map[string]any
	Logger   Logger
	Services *ServiceRegistry
	WorkDir  string

	moduleConfigs map[string]map[string]any
}

// NewEnvironment creates an environment with a fresh service registry and a
// no-op logger.
func NewEnvironment() *Environment {
	return &Environment{
		Config:        map[string]any{},
		Logger:        NopLogger(),
		Services:      NewServiceRegistry(),
		moduleConfigs: map[string]map[string]any{},
	}
}

// SetModuleConfig sets host-level configuration overrides for one module ID.
func (e *Environment) SetModuleConfig(id string, cfg map[string]any) {
	if e.moduleConfigs == nil {
		e.moduleConfigs = map[string]map[string]any{}
	}
	copied := make(map[string]any, len(cfg))
	for k, v := range cfg {
		copied[k] = v
	}
	e.moduleConfigs[id] = copied
}

// ForModule builds the isolated environment for a single module metadata.
func (e *Environment) ForModule(meta *Metadata) *Environment {
	merged := map[string]any{}
	if meta != nil {
		for key, field := range meta.Spec.ConfigSchema {
			if field.Default != nil {
				merged[key] = field.Default
			}
		}
	}
	for key, value := range e.Config {
		merged[key] = value
	}
	if meta != nil {
		for key, value := range e.moduleConfigs[meta.Metadata.ID] {
			merged[key] = value
		}
	}
	services := e.Services
	if services == nil {
		services = NewServiceRegistry()
	}
	logger := e.Logger
	if logger == nil {
		logger = NopLogger()
	}
	return &Environment{
		Config:        merged,
		Logger:        logger,
		Services:      services,
		WorkDir:       e.WorkDir,
		moduleConfigs: e.moduleConfigs,
	}
}

// ConfigString returns a string configuration value or def.
func (e *Environment) ConfigString(key, def string) string {
	if e == nil {
		return def
	}
	v, ok := e.Config[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return def
		}
		return t
	default:
		return fmt.Sprintf("%v", v)
	}
}

// ConfigBool returns a boolean configuration value or def.
func (e *Environment) ConfigBool(key string, def bool) bool {
	if e == nil {
		return def
	}
	v, ok := e.Config[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(t)); err == nil {
			return b
		}
	}
	return def
}

// ConfigInt returns an integer configuration value or def.
func (e *Environment) ConfigInt(key string, def int) int {
	if e == nil {
		return def
	}
	v, ok := e.Config[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			return n
		}
	}
	return def
}
