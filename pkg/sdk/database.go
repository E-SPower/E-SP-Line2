package sdk

import (
	"context"
	"fmt"
	"time"
)

// CentralDatabaseService is the well-known service name provided by the
// bundled central database module (example/central-database).
const CentralDatabaseService = "central-database"

// KVItem is one entry returned by CentralDatabase.List.
type KVItem struct {
	Namespace string    `json:"namespace"`
	Key       string    `json:"key"`
	Value     []byte    `json:"value"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CentralDatabase is the contract of the shared central database service.
// Modules resolve it through Environment.Services with the well-known name
// CentralDatabaseService:
//
//	svc, ok := env.Services.Get(sdk.CentralDatabaseService)
//	db, ok := svc.(sdk.CentralDatabase)
//
// The raw *gorm.DB is exposed through DB() so modules that need relational
// tables can use it directly, while namespaced Put/Get/List/Delete provide a
// dependency-free rapid-development store.
type CentralDatabase interface {
	Driver() string
	DB() any
	Ping(ctx context.Context) error
	Put(ctx context.Context, namespace, key string, value []byte) error
	Get(ctx context.Context, namespace, key string) (value []byte, found bool, err error)
	Delete(ctx context.Context, namespace, key string) error
	List(ctx context.Context, namespace, prefix string) ([]KVItem, error)
}

// ResolveCentralDatabase returns the central database service from env.
func ResolveCentralDatabase(env *Environment) (CentralDatabase, error) {
	if env == nil || env.Services == nil {
		return nil, fmt.Errorf("%w: %s", ErrServiceNotFound, CentralDatabaseService)
	}
	svc, ok := env.Services.Get(CentralDatabaseService)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrServiceNotFound, CentralDatabaseService)
	}
	db, ok := svc.(CentralDatabase)
	if !ok {
		return nil, fmt.Errorf("service %s has unexpected type %T", CentralDatabaseService, svc)
	}
	return db, nil
}
