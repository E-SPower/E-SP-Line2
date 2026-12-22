package service

import (
	"context"
	"fmt"
	"os"

	centraldatabase "github.com/e-spl/e-sp-line2/example/central-database"
	"github.com/e-spl/e-sp-line2/internal/config"
	"github.com/e-spl/e-sp-line2/pkg/logger"
	"github.com/e-spl/e-sp-line2/pkg/sdk"
	"gorm.io/gorm"
)

// ModuleService owns the module registry used by the running server. Module
// metadata is scanned from module.yaml files, and built-in Go implementations
// are bound to their descriptors before the global modules start.
type ModuleService struct {
	Registry *sdk.Registry
	Dir      string
}

type moduleLogger struct{}

func (moduleLogger) Debugf(format string, args ...any) {
	logger.Debug(fmt.Sprintf(format, args...))
}
func (moduleLogger) Infof(format string, args ...any) { logger.Infof(format, args...) }
func (moduleLogger) Warnf(format string, args ...any) {
	logger.Warn(fmt.Sprintf(format, args...))
}
func (moduleLogger) Errorf(format string, args ...any) {
	logger.Error(fmt.Sprintf(format, args...))
}

// NewModuleService scans cfg.Module.ModulesDir, binds the bundled central
// database module to the host's shared GORM connection (so it is available as
// a global service without opening a second database) and starts bound
// modules in priority order.
func NewModuleService(cfg *config.Config, db *gorm.DB) (*ModuleService, error) {
	dir := "example"
	if cfg != nil && cfg.Module.ModulesDir != "" {
		dir = cfg.Module.ModulesDir
	}

	env := sdk.NewEnvironment()
	// Wire the host logger through a small adapter; the SDK itself stays
	// independent from the project logger and from internal/ packages.
	env.Logger = moduleLogger{}

	registry := sdk.NewRegistryWithEnvironment(env)
	if _, err := os.Stat(dir); err == nil {
		if _, err := registry.LoadDir(dir); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	// Bind the built-in central database implementation when its metadata is
	// present. It reuses the host connection and registers itself under the
	// well-known global service name.
	if meta, ok := registry.Get(centraldatabase.ModuleID); ok && meta != nil {
		if err := registry.Bind(centraldatabase.ModuleID, centraldatabase.NewWithDB(db)); err != nil {
			return nil, err
		}
	}

	if err := registry.StartAll(context.Background()); err != nil {
		return nil, err
	}
	logger.Infof("Modules ready (dir=%s, registered=%d, global=%d)",
		dir, len(registry.List()), len(registry.Global()))
	return &ModuleService{Registry: registry, Dir: dir}, nil
}

// List returns every registered module descriptor.
func (s *ModuleService) List() []*sdk.Descriptor {
	if s == nil || s.Registry == nil {
		return nil
	}
	return s.Registry.List()
}

// Global returns modules whose effective scope is global.
func (s *ModuleService) Global() []*sdk.Descriptor {
	if s == nil || s.Registry == nil {
		return nil
	}
	return s.Registry.Global()
}

// DefaultGlobal returns modules available globally by default.
func (s *ModuleService) DefaultGlobal() []*sdk.Descriptor {
	if s == nil || s.Registry == nil {
		return nil
	}
	return s.Registry.DefaultGlobal()
}

// Get returns one descriptor by module ID.
func (s *ModuleService) Get(id string) (*sdk.Descriptor, bool) {
	if s == nil || s.Registry == nil {
		return nil, false
	}
	for _, d := range s.Registry.List() {
		if d.Metadata != nil && d.Metadata.Metadata.ID == id {
			return d, true
		}
	}
	return nil, false
}

// Health refreshes and returns module health.
func (s *ModuleService) Health(ctx context.Context) map[string]sdk.HealthStatus {
	if s == nil || s.Registry == nil {
		return nil
	}
	return s.Registry.Health(ctx)
}

// Close stops every started module.
func (s *ModuleService) Close(ctx context.Context) error {
	if s == nil || s.Registry == nil {
		return nil
	}
	return s.Registry.StopAll(ctx)
}
