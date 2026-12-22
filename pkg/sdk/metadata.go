// Package sdk contains the public contract and helpers for building E-SP-Line2
// modules quickly.
//
// A module is described by a module.yaml document (the single source of truth
// for its identity, type, scope and configuration schema) and an optional Go
// implementation that satisfies the Module interface. The Registry validates
// and indexes metadata, binds implementations, and drives the module lifecycle.
package sdk

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// APIVersionV1 is the only module metadata API version currently supported.
	APIVersionV1 = "esp-line2/v1"
	// KindModule is the required kind for module metadata documents.
	KindModule = "Module"
	// DefaultMetadataFile is the file name every module directory must provide.
	DefaultMetadataFile = "module.yaml"
)

// ModuleType classifies a module by its role in the system.
type ModuleType string

const (
	// ModuleTypeCentral is a shared core component such as the central database.
	// Central modules are always global and are globally available by default.
	ModuleTypeCentral ModuleType = "central"
	// ModuleTypePlugin is an optional extension module.
	ModuleTypePlugin ModuleType = "plugin"
	// ModuleTypeAdapter is an adapter module that connects a platform.
	ModuleTypeAdapter ModuleType = "adapter"
)

// ModuleScope describes where a module instance is available.
type ModuleScope string

const (
	// ScopeGlobal registers a single shared module usable by all consumers.
	ScopeGlobal ModuleScope = "global"
	// ScopeInstance means the module is materialised per instance.
	ScopeInstance ModuleScope = "instance"
)

// Metadata is the root document of a module.yaml file.
type Metadata struct {
	APIVersion string         `yaml:"apiVersion" json:"api_version"`
	Kind       string         `yaml:"kind" json:"kind"`
	Metadata   ModuleIdentity `yaml:"metadata" json:"metadata"`
	Spec       ModuleSpec     `yaml:"spec" json:"spec"`
}

// ModuleIdentity carries human and versioning metadata.
type ModuleIdentity struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Version     string   `yaml:"version" json:"version"`
	Description string   `yaml:"description" json:"description"`
	Author      string   `yaml:"author,omitempty" json:"author,omitempty"`
	License     string   `yaml:"license,omitempty" json:"license,omitempty"`
	Homepage    string   `yaml:"homepage,omitempty" json:"homepage,omitempty"`
	Icon        string   `yaml:"icon,omitempty" json:"icon,omitempty"`
	Tags        []string `yaml:"tags,omitempty" json:"tags,omitempty"`
}

// ModuleSpec describes behaviour, dependencies and configuration.
type ModuleSpec struct {
	Type           ModuleType             `yaml:"type" json:"type"`
	Scope          ModuleScope            `yaml:"scope,omitempty" json:"scope"`
	DefaultGlobal  *bool                  `yaml:"default_global,omitempty" json:"default_global,omitempty"`
	Priority       int                    `yaml:"priority,omitempty" json:"priority"`
	Entry          string                 `yaml:"entry" json:"entry"`
	Provides       []string               `yaml:"provides,omitempty" json:"provides,omitempty"`
	Requires       []string               `yaml:"requires,omitempty" json:"requires,omitempty"`
	Capabilities   []string               `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	ConfigSchema   map[string]ConfigField `yaml:"config_schema,omitempty" json:"config_schema,omitempty"`
	Compatibility  string                 `yaml:"compatibility,omitempty" json:"compatibility,omitempty"`
	Deprecated     bool                   `yaml:"deprecated,omitempty" json:"deprecated,omitempty"`
	DeprecationMsg string                 `yaml:"deprecation_message,omitempty" json:"deprecation_message,omitempty"`
}

// ConfigField describes one configuration item exposed by a module.
type ConfigField struct {
	Label       string   `yaml:"label,omitempty" json:"label,omitempty"`
	Type        string   `yaml:"type,omitempty" json:"type,omitempty"` // text, password, number, boolean, select
	Required    bool     `yaml:"required,omitempty" json:"required,omitempty"`
	Placeholder string   `yaml:"placeholder,omitempty" json:"placeholder,omitempty"`
	Help        string   `yaml:"help,omitempty" json:"help,omitempty"`
	Default     any      `yaml:"default,omitempty" json:"default,omitempty"`
	Options     []string `yaml:"options,omitempty" json:"options,omitempty"`
}

// ValidationError is a single, addressable metadata validation problem.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

// ValidationErrors aggregates every problem found in a metadata document.
type ValidationErrors []*ValidationError

func (e ValidationErrors) Error() string {
	parts := make([]string, 0, len(e))
	for _, err := range e {
		parts = append(parts, err.Error())
	}
	return strings.Join(parts, "; ")
}

var (
	moduleIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	versionPattern  = regexp.MustCompile(`^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$`)
	configKeyRegex  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// ServiceNamePattern is the pattern shared by module IDs and provided
	// service names.
	ServiceNamePattern = moduleIDPattern
)

// ParseMetadata parses and validates a module.yaml document.
func ParseMetadata(data []byte) (*Metadata, error) {
	var meta Metadata
	if err := yaml.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("invalid module metadata YAML: %w", err)
	}
	if err := meta.Validate(); err != nil {
		return nil, err
	}
	return &meta, nil
}

// LoadMetadata reads, parses and validates a module.yaml file.
func LoadMetadata(path string) (*Metadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read module metadata %s: %w", path, err)
	}
	meta, err := ParseMetadata(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return meta, nil
}

// LoadMetadataFromDir loads <dir>/module.yaml.
func LoadMetadataFromDir(dir string) (*Metadata, error) {
	return LoadMetadata(filepath.Join(dir, DefaultMetadataFile))
}

// MustParseMetadata parses metadata and panics on failure. It is convenient
// for package-level constructors whose metadata is embedded in the binary.
func MustParseMetadata(data []byte) *Metadata {
	meta, err := ParseMetadata(data)
	if err != nil {
		panic(err)
	}
	return meta
}

// MustLoadMetadataFromDir loads metadata and panics on failure.
func MustLoadMetadataFromDir(dir string) *Metadata {
	meta, err := LoadMetadataFromDir(dir)
	if err != nil {
		panic(err)
	}
	return meta
}

// IsDefaultGlobal reports whether the module is available globally without an
// explicit activation. Central modules default to true; every other type
// defaults to false unless default_global is explicitly set.
func (m *Metadata) IsDefaultGlobal() bool {
	if m == nil {
		return false
	}
	if m.Spec.DefaultGlobal != nil {
		return *m.Spec.DefaultGlobal
	}
	return m.Spec.Type == ModuleTypeCentral
}

// IsGlobal reports whether the effective scope is global.
func (m *Metadata) IsGlobal() bool {
	return m != nil && m.Spec.Scope == ScopeGlobal
}

// Validate normalises defaults and checks every metadata invariant. It returns
// a ValidationErrors value containing all problems instead of stopping at the
// first one.
func (m *Metadata) Validate() error {
	if m == nil {
		return ValidationErrors{{Field: "metadata", Message: "metadata is nil"}}
	}
	var errs ValidationErrors
	add := func(field, message string) {
		errs = append(errs, &ValidationError{Field: field, Message: message})
	}

	// Normalise whitespace before validating.
	m.APIVersion = strings.TrimSpace(m.APIVersion)
	m.Kind = strings.TrimSpace(m.Kind)
	m.Metadata.ID = strings.TrimSpace(m.Metadata.ID)
	m.Metadata.Name = strings.TrimSpace(m.Metadata.Name)
	m.Metadata.Version = strings.TrimSpace(m.Metadata.Version)
	m.Metadata.Description = strings.TrimSpace(m.Metadata.Description)
	m.Spec.Type = ModuleType(strings.TrimSpace(string(m.Spec.Type)))
	m.Spec.Scope = ModuleScope(strings.TrimSpace(string(m.Spec.Scope)))
	m.Spec.Entry = strings.TrimSpace(m.Spec.Entry)

	if m.APIVersion == "" {
		add("apiVersion", "is required")
	} else if m.APIVersion != APIVersionV1 {
		add("apiVersion", fmt.Sprintf("unsupported value %q (want %q)", m.APIVersion, APIVersionV1))
	}
	if m.Kind == "" {
		add("kind", "is required")
	} else if m.Kind != KindModule {
		add("kind", fmt.Sprintf("unsupported value %q (want %q)", m.Kind, KindModule))
	}

	if m.Metadata.ID == "" {
		add("metadata.id", "is required")
	} else if !moduleIDPattern.MatchString(m.Metadata.ID) {
		add("metadata.id", fmt.Sprintf("invalid id %q (use lowercase kebab-case)", m.Metadata.ID))
	}
	if m.Metadata.Name == "" {
		add("metadata.name", "is required")
	}
	if m.Metadata.Version == "" {
		add("metadata.version", "is required")
	} else if !versionPattern.MatchString(m.Metadata.Version) {
		add("metadata.version", fmt.Sprintf("invalid version %q (want semantic version such as 1.0.0)", m.Metadata.Version))
	}
	if m.Metadata.Description == "" {
		add("metadata.description", "is required")
	}
	m.Metadata.Tags = normaliseStringList(m.Metadata.Tags)

	switch m.Spec.Type {
	case ModuleTypeCentral, ModuleTypePlugin, ModuleTypeAdapter:
	case "":
		add("spec.type", "is required (central, plugin or adapter)")
	default:
		add("spec.type", fmt.Sprintf("unsupported value %q (want central, plugin or adapter)", m.Spec.Type))
	}

	if m.Spec.Scope == "" {
		m.Spec.Scope = ScopeGlobal
	}
	switch m.Spec.Scope {
	case ScopeGlobal, ScopeInstance:
	default:
		add("spec.scope", fmt.Sprintf("unsupported value %q (want global or instance)", m.Spec.Scope))
	}
	// Central components exist once for the whole process and are global by
	// definition. If the YAML omits scope, default it to global; if it
	// explicitly asks for instance scope, report the contradiction.
	if m.Spec.Type == ModuleTypeCentral {
		if m.Spec.Scope == ScopeInstance {
			add("spec.scope", "central modules must use global scope")
		}
		if m.Spec.DefaultGlobal == nil {
			t := true
			m.Spec.DefaultGlobal = &t
		}
	} else if m.Spec.DefaultGlobal == nil {
		f := false
		m.Spec.DefaultGlobal = &f
	}
	if *m.Spec.DefaultGlobal && m.Spec.Scope != ScopeGlobal {
		add("spec.default_global", "requires spec.scope to be global")
	}

	if m.Spec.Entry == "" {
		add("spec.entry", "is required (for example go:github.com/e-spl/e-sp-line2/example/my-module)")
	}

	seenProvides := map[string]bool{}
	for i, name := range m.Spec.Provides {
		name = strings.TrimSpace(name)
		m.Spec.Provides[i] = name
		if name == "" || !ServiceNamePattern.MatchString(name) {
			add(fmt.Sprintf("spec.provides[%d]", i), fmt.Sprintf("invalid service name %q", name))
		} else if seenProvides[name] {
			add(fmt.Sprintf("spec.provides[%d]", i), fmt.Sprintf("duplicate service name %q", name))
		}
		seenProvides[name] = true
	}

	for i, dep := range m.Spec.Requires {
		dep = strings.TrimSpace(dep)
		m.Spec.Requires[i] = dep
		if dep == "" || !moduleIDPattern.MatchString(dep) {
			add(fmt.Sprintf("spec.requires[%d]", i), fmt.Sprintf("invalid module id %q", dep))
		} else if dep == m.Metadata.ID {
			add(fmt.Sprintf("spec.requires[%d]", i), "module cannot require itself")
		}
	}

	m.Spec.Capabilities = normaliseStringList(m.Spec.Capabilities)
	if m.Spec.ConfigSchema == nil {
		m.Spec.ConfigSchema = map[string]ConfigField{}
	}
	keys := make([]string, 0, len(m.Spec.ConfigSchema))
	for key := range m.Spec.ConfigSchema {
		keys = append(keys, key)
	}
	for _, key := range keys {
		field := m.Spec.ConfigSchema[key]
		fieldPath := "spec.config_schema." + key
		if !configKeyRegex.MatchString(key) {
			add(fieldPath, fmt.Sprintf("invalid config key %q (use lowercase snake_case)", key))
		}
		ft := strings.TrimSpace(field.Type)
		if ft == "" {
			ft = "text"
		}
		switch ft {
		case "text", "password", "number", "boolean", "select":
		default:
			add(fieldPath+".type", fmt.Sprintf("unsupported type %q (want text, password, number, boolean or select)", field.Type))
		}
		if ft == "select" && len(field.Options) == 0 {
			add(fieldPath+".options", "select fields must declare options")
		}
		field.Type = ft
		m.Spec.ConfigSchema[key] = field
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

func normaliseStringList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// DefaultConfig returns the defaults declared by the metadata's config_schema.
func (m *Metadata) DefaultConfig() map[string]any {
	out := map[string]any{}
	if m == nil {
		return out
	}
	for key, field := range m.Spec.ConfigSchema {
		if field.Default != nil {
			out[key] = field.Default
		}
	}
	return out
}
