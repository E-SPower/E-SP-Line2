package centraldatabase

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/e-spl/e-sp-line2/pkg/sdk"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestEmbeddedMetadataIsCentralGlobalByDefault(t *testing.T) {
	meta := MustMetadata()
	if meta.APIVersion != sdk.APIVersionV1 || meta.Kind != sdk.KindModule {
		t.Fatalf("unexpected apiVersion/kind: %s/%s", meta.APIVersion, meta.Kind)
	}
	if meta.Metadata.ID != ModuleID {
		t.Fatalf("id = %q, want %q", meta.Metadata.ID, ModuleID)
	}
	if meta.Spec.Type != sdk.ModuleTypeCentral {
		t.Fatalf("type = %q, want central", meta.Spec.Type)
	}
	if meta.Spec.Scope != sdk.ScopeGlobal {
		t.Fatalf("scope = %q, want global", meta.Spec.Scope)
	}
	if !meta.IsDefaultGlobal() || !meta.IsGlobal() {
		t.Fatalf("central database must be global by default")
	}
	if meta.Spec.Priority <= 0 {
		t.Fatalf("priority should let the central module start early, got %d", meta.Spec.Priority)
	}
}

func TestRegistryLoadsExampleAsDefaultGlobal(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	reg := sdk.NewRegistry()
	loaded, err := reg.LoadDir(filepath.Join(root, "example"))
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if len(loaded) == 0 {
		t.Fatalf("expected example modules to load")
	}
	meta, ok := reg.Get(ModuleID)
	if !ok || meta == nil {
		t.Fatalf("central-database metadata not registered")
	}
	globals := reg.DefaultGlobal()
	found := false
	for _, d := range globals {
		if d.Metadata.Metadata.ID == ModuleID {
			found = true
		}
	}
	if !found {
		t.Fatalf("central-database missing from DefaultGlobal: %+v", globals)
	}
}

func TestCentralDatabaseLifecycleAndKV(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "nested", "central.db")

	reg := sdk.NewRegistry()
	mod := New()
	reg.Register(mod)
	reg.SetModuleConfig(ModuleID, map[string]any{"driver": "sqlite", "dsn": dsn})

	if err := reg.StartAll(ctx); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	defer func() {
		if err := reg.StopAll(ctx); err != nil {
			t.Fatalf("StopAll: %v", err)
		}
	}()

	svc, err := sdk.ResolveCentralDatabase(reg.Environment())
	if err != nil {
		t.Fatalf("resolve service: %v", err)
	}
	if svc.Driver() != "sqlite" {
		t.Fatalf("driver = %q, want sqlite", svc.Driver())
	}
	if err := svc.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}

	if err := svc.Put(ctx, "demo", "hello", []byte("world")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	value, found, err := svc.Get(ctx, "demo", "hello")
	if err != nil || !found || string(value) != "world" {
		t.Fatalf("Get = %q,%v,%v", value, found, err)
	}

	// Update increments the version instead of creating a duplicate row.
	if err := svc.Put(ctx, "demo", "hello", []byte("again")); err != nil {
		t.Fatalf("Put update: %v", err)
	}
	if err := svc.Put(ctx, "demo", "other", []byte("x")); err != nil {
		t.Fatalf("Put other: %v", err)
	}
	if err := svc.Put(ctx, "other-ns", "hello", []byte("ns")); err != nil {
		t.Fatalf("Put other namespace: %v", err)
	}

	items, err := svc.List(ctx, "demo", "")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("List len = %d, want 2: %+v", len(items), items)
	}
	if items[0].Key != "hello" || items[0].Version != 2 || string(items[0].Value) != "again" {
		t.Fatalf("updated item = %+v", items[0])
	}
	prefixed, err := svc.List(ctx, "demo", "hel")
	if err != nil || len(prefixed) != 1 || prefixed[0].Key != "hello" {
		t.Fatalf("prefix list = %+v, err=%v", prefixed, err)
	}

	if err := svc.Delete(ctx, "demo", "hello"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, err := svc.Get(ctx, "demo", "hello"); err != nil || found {
		t.Fatalf("Get after delete = found:%v err:%v", found, err)
	}
	// Deleting a missing key is idempotent.
	if err := svc.Delete(ctx, "demo", "hello"); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}

	// The concrete module exposes the raw GORM handle for relational access.
	if raw := svc.DB(); raw == nil {
		t.Fatalf("DB() returned nil")
	}
	// Invalid keys are rejected consistently.
	if err := svc.Put(ctx, "", "k", []byte("v")); err == nil {
		t.Fatalf("expected empty namespace error")
	}
	if _, _, err := svc.Get(ctx, "demo", " "); err == nil {
		t.Fatalf("expected empty key error")
	}
}

func TestSharedDBIsNotClosedByStop(t *testing.T) {
	ctx := context.Background()
	host, err := gorm.Open(sqlite.Open("file:shared?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Skipf("sqlite unavailable (CGO may be disabled): %v", err)
	}
	mod := NewWithDB(host)
	reg := sdk.NewRegistry()
	if err := reg.Register(mod); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := reg.StartAll(ctx); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	if err := reg.StopAll(ctx); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
	sqlDB, err := host.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		t.Fatalf("shared DB should stay open after module stop: %v", err)
	}
}
