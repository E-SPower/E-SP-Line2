package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/e-spl/e-sp-line2/internal/config"
	"github.com/e-spl/e-sp-line2/pkg/logger"
	"github.com/e-spl/e-sp-line2/pkg/sdk"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestModuleServiceLoadsCentralDatabaseGlobally(t *testing.T) {
	logger.Init("error")
	ctx := context.Background()

	host, err := gorm.Open(sqlite.Open("file:module-service-test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open host db: %v", err)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Module: config.ModuleConfig{ModulesDir: filepath.Join(root, "example")}}

	svc, err := NewModuleService(cfg, host)
	if err != nil {
		t.Fatalf("NewModuleService: %v", err)
	}
	defer func() {
		if err := svc.Close(ctx); err != nil {
			t.Fatalf("close modules: %v", err)
		}
	}()

	desc, ok := svc.Get("central-database")
	if !ok {
		t.Fatalf("central-database descriptor missing")
	}
	if !desc.Bound || desc.State != sdk.StateStarted {
		t.Fatalf("central-database state = %+v", desc)
	}
	if !desc.Metadata.IsGlobal() || !desc.Metadata.IsDefaultGlobal() {
		t.Fatalf("central-database should be a default global module")
	}
	defaults := svc.DefaultGlobal()
	if len(defaults) != 1 || defaults[0].Metadata.Metadata.ID != "central-database" {
		t.Fatalf("DefaultGlobal = %+v", defaults)
	}

	// The module is exposed through the shared service registry and reuses the
	// host connection.
	central, err := sdk.ResolveCentralDatabase(svc.Registry.Environment())
	if err != nil {
		t.Fatalf("resolve central database: %v", err)
	}
	if central.DB() != host {
		t.Fatalf("central database should reuse the host *gorm.DB")
	}
	if err := central.Put(ctx, "service-test", "k", []byte("v")); err != nil {
		t.Fatalf("Put via global service: %v", err)
	}
	if got := svc.Health(ctx)["central-database"]; got.Status != sdk.HealthHealthy {
		t.Fatalf("health = %+v", got)
	}
}
