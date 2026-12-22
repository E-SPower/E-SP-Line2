package sdk

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const validMetadataYAML = `apiVersion: esp-line2/v1
kind: Module
metadata:
  id: demo-module
  name: Demo Module
  version: 1.2.3
  description: A demo module
spec:
  type: plugin
  entry: go:example.com/demo
  config_schema:
    endpoint:
      label: Endpoint
      type: text
      default: http://localhost
`

func TestParseMetadataDefaultsAndCentralScope(t *testing.T) {
	meta, err := ParseMetadata([]byte(`apiVersion: esp-line2/v1
kind: Module
metadata:
  id: shared-db
  name: Shared DB
  version: 1.0.0
  description: shared database
spec:
  type: central
  entry: go:example.com/shared-db
`))
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.Spec.Scope != ScopeGlobal {
		t.Fatalf("central scope = %q, want global", meta.Spec.Scope)
	}
	if !meta.IsGlobal() || !meta.IsDefaultGlobal() {
		t.Fatalf("central module must be global and default-global")
	}
	if meta.Spec.DefaultGlobal == nil || !*meta.Spec.DefaultGlobal {
		t.Fatalf("default_global pointer should be normalised to true")
	}
}

func TestParseMetadataRejectsInvalidDocuments(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "bad apiVersion",
			yaml: "apiVersion: v2\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec: {type: plugin, entry: x}",
			want: "apiVersion",
		},
		{
			name: "bad kind",
			yaml: "apiVersion: esp-line2/v1\nkind: Widget\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec: {type: plugin, entry: x}",
			want: "kind",
		},
		{
			name: "missing id",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {name: A, version: 1.0.0, description: d}\nspec: {type: plugin, entry: x}",
			want: "metadata.id",
		},
		{
			name: "invalid id",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: Bad_ID, name: A, version: 1.0.0, description: d}\nspec: {type: plugin, entry: x}",
			want: "metadata.id",
		},
		{
			name: "bad version",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: v1, description: d}\nspec: {type: plugin, entry: x}",
			want: "metadata.version",
		},
		{
			name: "bad type",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec: {type: unknown, entry: x}",
			want: "spec.type",
		},
		{
			name: "central instance scope",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec: {type: central, scope: instance, entry: x}",
			want: "central modules must use global scope",
		},
		{
			name: "missing entry",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec: {type: plugin}",
			want: "spec.entry",
		},
		{
			name: "self require",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec: {type: plugin, entry: x, requires: [a]}",
			want: "cannot require itself",
		},
		{
			name: "bad config field type",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec:\n  type: plugin\n  entry: x\n  config_schema:\n    k: {type: mystery}",
			want: "spec.config_schema.k.type",
		},
		{
			name: "select without options",
			yaml: "apiVersion: esp-line2/v1\nkind: Module\nmetadata: {id: a, name: A, version: 1.0.0, description: d}\nspec:\n  type: plugin\n  entry: x\n  config_schema:\n    k: {type: select}",
			want: "select fields must declare options",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseMetadata([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("expected validation error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
			var verrs ValidationErrors
			if !errors.As(err, &verrs) {
				t.Fatalf("expected ValidationErrors, got %T", err)
			}
		})
	}
}

func TestParseMetadataValidPluginIsNotDefaultGlobal(t *testing.T) {
	meta, err := ParseMetadata([]byte(validMetadataYAML))
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.IsDefaultGlobal() {
		t.Fatalf("plugin should not be default-global")
	}
	if meta.Spec.Scope != ScopeGlobal {
		t.Fatalf("default scope = %q, want global", meta.Spec.Scope)
	}
	if meta.DefaultConfig()["endpoint"] != "http://localhost" {
		t.Fatalf("default config missing: %+v", meta.DefaultConfig())
	}
}

func TestLoadDirRegistersAndRejectsDuplicates(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "alpha", strings.ReplaceAll(validMetadataYAML, "demo-module", "alpha"))
	// A directory without module.yaml is ignored.
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}

	reg := NewRegistry()
	loaded, err := reg.LoadDir(root)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Metadata.ID != "alpha" {
		t.Fatalf("loaded = %+v", loaded)
	}
	list := reg.List()
	if len(list) != 1 || list[0].Metadata.Metadata.ID != "alpha" || list[0].Bound {
		t.Fatalf("unexpected descriptors: %+v", list)
	}

	// Duplicate IDs across directories are rejected.
	writeModule(t, root, "alpha-copy", strings.ReplaceAll(validMetadataYAML, "demo-module", "alpha"))
	if _, err := reg.LoadDir(root); !errors.Is(err, ErrModuleAlreadyRegistered) {
		t.Fatalf("duplicate load error = %v", err)
	}
}

func writeModule(t *testing.T, root, dir, content string) {
	t.Helper()
	path := filepath.Join(root, dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "module.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type recordingModule struct {
	*BaseModule
	mu     *sync.Mutex
	events *[]string
	name   string
	failOn string
}

func (m *recordingModule) Init(ctx context.Context, env *Environment) error {
	m.mu.Lock()
	*m.events = append(*m.events, "init:"+m.name)
	m.mu.Unlock()
	if m.failOn == "init" {
		return errors.New("init failed")
	}
	return nil
}

func (m *recordingModule) Start(ctx context.Context) error {
	m.mu.Lock()
	*m.events = append(*m.events, "start:"+m.name)
	m.mu.Unlock()
	if m.failOn == "start" {
		return errors.New("start failed")
	}
	return nil
}

func (m *recordingModule) Stop(ctx context.Context) error {
	m.mu.Lock()
	*m.events = append(*m.events, "stop:"+m.name)
	m.mu.Unlock()
	return nil
}

func metaFor(id string, priority int, requires ...string) *Metadata {
	meta := &Metadata{
		APIVersion: APIVersionV1,
		Kind:       KindModule,
		Metadata: ModuleIdentity{
			ID:          id,
			Name:        id,
			Version:     "1.0.0",
			Description: "test module",
		},
		Spec: ModuleSpec{
			Type:     ModuleTypePlugin,
			Priority: priority,
			Entry:    "go:example.com/" + id,
			Requires: requires,
		},
	}
	return meta
}

func TestStartAllOrderRollbackAndStop(t *testing.T) {
	ctx := context.Background()
	var events []string
	var mu sync.Mutex
	rec := func(id string, priority int, failOn string, requires ...string) *recordingModule {
		return &recordingModule{
			BaseModule: NewBaseModule(metaFor(id, priority, requires...)),
			mu:         &mu,
			events:     &events,
			name:       id,
			failOn:     failOn,
		}
	}

	reg := NewRegistry()
	// High priority should start first; rollback stops already-started modules.
	if err := reg.Register(rec("late", 1, "")); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(rec("early", 10, "")); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(rec("broken", 5, "start")); err != nil {
		t.Fatal(err)
	}
	err := reg.StartAll(ctx)
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("StartAll error = %v", err)
	}
	want := []string{"init:early", "start:early", "init:broken", "start:broken", "stop:early"}
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", events, want)
	}

	// Recover the broken module and verify deterministic start/stop ordering.
	broken := reg.entries["broken"].module.(*recordingModule)
	broken.failOn = ""
	events = nil
	if err := reg.StartAll(ctx); err != nil {
		t.Fatalf("StartAll retry: %v", err)
	}
	wantStart := []string{"init:early", "start:early", "init:broken", "start:broken", "init:late", "start:late"}
	if strings.Join(events, ",") != strings.Join(wantStart, ",") {
		t.Fatalf("start events = %v, want %v", events, wantStart)
	}
	events = nil
	if err := reg.StopAll(ctx); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
	wantStop := []string{"stop:late", "stop:broken", "stop:early"}
	if strings.Join(events, ",") != strings.Join(wantStop, ",") {
		t.Fatalf("stop events = %v, want %v", events, wantStop)
	}
}

func TestMissingDependencyIsRejected(t *testing.T) {
	var events []string
	var mu sync.Mutex
	reg := NewRegistry()
	m := &recordingModule{
		BaseModule: NewBaseModule(metaFor("consumer", 0, "absent")),
		mu:         &mu,
		events:     &events,
		name:       "consumer",
	}
	if err := reg.Register(m); err != nil {
		t.Fatal(err)
	}
	if err := reg.StartAll(context.Background()); !errors.Is(err, ErrMissingDependency) {
		t.Fatalf("error = %v, want ErrMissingDependency", err)
	}
}

func TestEnvironmentConfigOverridesAndServices(t *testing.T) {
	env := NewEnvironment()
	env.SetModuleConfig("demo", map[string]any{
		"endpoint": "http://override",
		"retries":  3,
		"enabled":  true,
	})
	meta, err := ParseMetadata([]byte(strings.ReplaceAll(validMetadataYAML, "demo-module", "demo")))
	if err != nil {
		t.Fatal(err)
	}
	meta.Spec.ConfigSchema["retries"] = ConfigField{Type: "number", Default: 1}
	meta.Spec.ConfigSchema["enabled"] = ConfigField{Type: "boolean", Default: false}
	modEnv := env.ForModule(meta)
	if got := modEnv.ConfigString("endpoint", "fallback"); got != "http://override" {
		t.Fatalf("endpoint = %q", got)
	}
	if got := modEnv.ConfigInt("retries", 0); got != 3 {
		t.Fatalf("retries = %d", got)
	}
	if !modEnv.ConfigBool("enabled", false) {
		t.Fatalf("enabled should be true")
	}

	if err := modEnv.Services.Provide("database", "db-handle"); err != nil {
		t.Fatal(err)
	}
	if err := modEnv.Services.Provide("database", "again"); err == nil {
		t.Fatalf("duplicate Provide should fail")
	}
	if got, ok := env.Services.Get("database"); !ok || got != "db-handle" {
		t.Fatalf("shared service = %v,%v", got, ok)
	}
	if _, err := ResolveCentralDatabase(modEnv); err == nil {
		t.Fatalf("expected type mismatch error for non-CentralDatabase service")
	}
}

func TestBuilderRapidDevelopmentPath(t *testing.T) {
	meta, err := ParseMetadata([]byte(validMetadataYAML))
	if err != nil {
		t.Fatal(err)
	}
	started := false
	mod := Define(meta).
		OnStart(func(ctx context.Context) error { started = true; return nil }).
		OnHealth(func(ctx context.Context) HealthStatus { return Healthy("ready") }).
		Build()

	reg := NewRegistry()
	if err := reg.Register(mod); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := reg.StartAll(context.Background()); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	if !started {
		t.Fatalf("OnStart hook did not run")
	}
	if h := mod.Health(context.Background()); h.Status != HealthHealthy {
		t.Fatalf("health = %+v", h)
	}
	if len(reg.Global()) != 1 || len(reg.DefaultGlobal()) != 0 {
		t.Fatalf("global=%d defaultGlobal=%d", len(reg.Global()), len(reg.DefaultGlobal()))
	}
}
