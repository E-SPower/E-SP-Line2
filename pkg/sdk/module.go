package sdk

import "context"

// Health states returned by Module.Health.
const (
	HealthHealthy   = "healthy"
	HealthDegraded  = "degraded"
	HealthUnhealthy = "unhealthy"
)

// HealthStatus is the structured health report of a module.
type HealthStatus struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// Healthy returns a healthy status.
func Healthy(message string) HealthStatus {
	return HealthStatus{Status: HealthHealthy, Message: message}
}

// Unhealthy returns an unhealthy status.
func Unhealthy(message string) HealthStatus {
	return HealthStatus{Status: HealthUnhealthy, Message: message}
}

// Module is the lifecycle contract every runnable module implements.
//
// Metadata must return the same metadata that is registered from module.yaml.
// Init is called once before Start, Start once before Stop, and Health may be
// called at any time after registration.
type Module interface {
	Metadata() *Metadata
	Init(ctx context.Context, env *Environment) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Health(ctx context.Context) HealthStatus
}

// Hooks holds optional lifecycle callbacks used by BaseModule.
type Hooks struct {
	OnInit   func(ctx context.Context, env *Environment) error
	OnStart  func(ctx context.Context) error
	OnStop   func(ctx context.Context) error
	OnHealth func(ctx context.Context) HealthStatus
}

// BaseModule is a ready-to-embed Module implementation with no-op defaults.
// Most modules only need to embed *BaseModule and override the methods they
// care about, or use Builder/Define for a declarative quick start.
type BaseModule struct {
	meta *Metadata
	Hooks
}

// NewBaseModule creates a module backed by the given metadata.
func NewBaseModule(meta *Metadata) *BaseModule {
	return &BaseModule{meta: meta}
}

// Metadata returns the module metadata.
func (b *BaseModule) Metadata() *Metadata {
	if b == nil {
		return nil
	}
	return b.meta
}

// Init invokes the OnInit hook when present.
func (b *BaseModule) Init(ctx context.Context, env *Environment) error {
	if b == nil || b.OnInit == nil {
		return nil
	}
	return b.OnInit(ctx, env)
}

// Start invokes the OnStart hook when present.
func (b *BaseModule) Start(ctx context.Context) error {
	if b == nil || b.OnStart == nil {
		return nil
	}
	return b.OnStart(ctx)
}

// Stop invokes the OnStop hook when present.
func (b *BaseModule) Stop(ctx context.Context) error {
	if b == nil || b.OnStop == nil {
		return nil
	}
	return b.OnStop(ctx)
}

// Health invokes the OnHealth hook when present, otherwise reports healthy.
func (b *BaseModule) Health(ctx context.Context) HealthStatus {
	if b == nil || b.OnHealth == nil {
		return Healthy("ok")
	}
	return b.OnHealth(ctx)
}

// Builder is a fluent helper for prototyping modules without declaring a new
// Go type. It supports the rapid-development path promoted by the SDK.
type Builder struct {
	base *BaseModule
}

// Define starts a module definition from metadata.
func Define(meta *Metadata) *Builder {
	return &Builder{base: NewBaseModule(meta)}
}

// OnInit sets the initialisation hook.
func (b *Builder) OnInit(fn func(ctx context.Context, env *Environment) error) *Builder {
	b.base.OnInit = fn
	return b
}

// OnStart sets the start hook.
func (b *Builder) OnStart(fn func(ctx context.Context) error) *Builder {
	b.base.OnStart = fn
	return b
}

// OnStop sets the stop hook.
func (b *Builder) OnStop(fn func(ctx context.Context) error) *Builder {
	b.base.OnStop = fn
	return b
}

// OnHealth sets the health hook.
func (b *Builder) OnHealth(fn func(ctx context.Context) HealthStatus) *Builder {
	b.base.OnHealth = fn
	return b
}

// Build returns the assembled module.
func (b *Builder) Build() *BaseModule {
	return b.base
}
