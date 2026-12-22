// Package centraldatabase is the reference central module: a shared central
// database usable by every other module through the global service registry.
//
// The module metadata lives in module.yaml (embedded into the binary). The Go
// implementation embeds *sdk.BaseModule and only supplies the lifecycle hooks
// and the CentralDatabase capability.
package centraldatabase

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/e-spl/e-sp-line2/pkg/sdk"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

//go:embed module.yaml
var moduleMetadataYAML []byte

const (
	// ModuleID is the stable module identifier declared in module.yaml.
	ModuleID = "central-database"
	// DefaultDriver is the default database driver.
	DefaultDriver = "sqlite"
	// DefaultDSN is the default SQLite path, relative to the process cwd.
	DefaultDSN = "data/central-database.db"
	// KVTableName is the table backing namespaced key-value storage.
	KVTableName = "module_kv"
)

// KVRecord is one row of the central database's namespaced key-value store.
// Modules that need relational access may reference this table or define
// their own migrations on the shared *gorm.DB.
type KVRecord struct {
	ID        uint      `gorm:"primaryKey" json:"-"`
	Namespace string    `gorm:"not null;uniqueIndex:idx_module_kv_ns_key;size:128" json:"namespace"`
	Key       string    `gorm:"not null;uniqueIndex:idx_module_kv_ns_key;size:255" json:"key"`
	Value     []byte    `gorm:"not null" json:"value"`
	Version   int64     `gorm:"not null;default:1" json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName pins the table name so it is stable across migrations.
func (KVRecord) TableName() string { return KVTableName }

// Ensure KVRecord satisfies the sdk item shape at compile time (field-by-field
// mapping is done in List).
var _ = KVRecord{}

// Module is the runnable central database module. It implements sdk.Module
// and sdk.CentralDatabase.
type Module struct {
	*sdk.BaseModule

	mu         sync.RWMutex
	db         *gorm.DB
	injectedDB *gorm.DB
	ownsDB     bool
	driver     string
	dsn        string
}

var (
	_ sdk.Module          = (*Module)(nil)
	_ sdk.CentralDatabase = (*Module)(nil)
)

// New creates a standalone central database module. Its Init hook opens the
// database described by the module config (driver/dsn).
func New() *Module {
	meta := sdk.MustParseMetadata(moduleMetadataYAML)
	m := &Module{
		BaseModule: sdk.NewBaseModule(meta),
		driver:     DefaultDriver,
		dsn:        DefaultDSN,
	}
	m.OnInit = m.init
	m.OnStart = m.start
	m.OnStop = m.stop
	m.OnHealth = m.health
	return m
}

// MustMetadata returns the embedded module metadata. It panics if module.yaml
// is invalid, which is caught by tests and at first use.
func MustMetadata() *sdk.Metadata {
	return sdk.MustParseMetadata(moduleMetadataYAML)
}

// NewWithDB creates a module that reuses an existing database connection
// (for example the host application's main *gorm.DB). Stop does not close an
// injected connection.
func NewWithDB(db *gorm.DB) *Module {
	m := New()
	m.injectedDB = db
	return m
}

func (m *Module) init(ctx context.Context, env *sdk.Environment) error {
	driver := strings.ToLower(strings.TrimSpace(env.ConfigString("driver", DefaultDriver)))
	dsn := strings.TrimSpace(env.ConfigString("dsn", DefaultDSN))

	m.mu.RLock()
	db := m.injectedDB
	m.mu.RUnlock()

	ownsDB := false
	var err error
	if db == nil {
		db, err = openDB(driver, dsn)
		if err != nil {
			return err
		}
		ownsDB = true
	} else if db.Dialector != nil {
		driver = db.Dialector.Name()
	}
	if err := db.WithContext(ctx).AutoMigrate(&KVRecord{}); err != nil {
		if ownsDB {
			closeGormDB(db)
		}
		return fmt.Errorf("migrate central database: %w", err)
	}

	m.mu.Lock()
	m.db = db
	m.ownsDB = ownsDB
	m.driver = driver
	m.dsn = dsn
	m.mu.Unlock()

	if env.Services != nil {
		if err := env.Services.Provide(sdk.CentralDatabaseService, m); err != nil {
			if ownsDB {
				m.mu.Lock()
				m.db = nil
				m.ownsDB = false
				m.mu.Unlock()
				closeGormDB(db)
			}
			return fmt.Errorf("provide service %s: %w", sdk.CentralDatabaseService, err)
		}
	}
	env.Logger.Infof("central database ready (driver=%s, shared=%v)", driver, !ownsDB)
	return nil
}

func (m *Module) start(ctx context.Context) error {
	return m.Ping(ctx)
}

func (m *Module) stop(ctx context.Context) error {
	m.mu.Lock()
	db := m.db
	owns := m.ownsDB
	m.db = nil
	m.ownsDB = false
	m.mu.Unlock()
	if owns && db != nil {
		return closeGormDB(db)
	}
	return nil
}

func (m *Module) health(ctx context.Context) sdk.HealthStatus {
	m.mu.RLock()
	db := m.db
	driver := m.driver
	m.mu.RUnlock()
	if db == nil {
		return sdk.Unhealthy("central database is closed")
	}
	checkCtx := ctx
	if checkCtx == nil {
		checkCtx = context.Background()
	}
	checkCtx, cancel := context.WithTimeout(checkCtx, 2*time.Second)
	defer cancel()
	sqlDB, err := db.DB()
	if err != nil {
		return sdk.Unhealthy(err.Error())
	}
	if err := sqlDB.PingContext(checkCtx); err != nil {
		return sdk.Unhealthy(err.Error())
	}
	return sdk.Healthy("driver=" + driver)
}

// Driver returns the active database driver name.
func (m *Module) Driver() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.driver
}

// DB returns the underlying *gorm.DB, or nil before Init/after Stop.
func (m *Module) DB() any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.db == nil {
		return nil
	}
	return m.db
}

// Gorm returns the typed *gorm.DB for module code that works with GORM.
func (m *Module) Gorm() *gorm.DB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.db
}

// Ping checks database connectivity.
func (m *Module) Ping(ctx context.Context) error {
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return errors.New("central database is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// Put inserts or updates a value and increments its version.
func (m *Module) Put(ctx context.Context, namespace, key string, value []byte) error {
	namespace, key, err := normaliseKVKey(namespace, key)
	if err != nil {
		return err
	}
	db := m.Gorm()
	if db == nil {
		return errors.New("central database is not initialized")
	}
	if value == nil {
		value = []byte{}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rec KVRecord
		if err := tx.Where("namespace = ? AND key = ?", namespace, key).Limit(1).Find(&rec).Error; err != nil {
			return err
		}
		if rec.ID == 0 {
			rec = KVRecord{
				Namespace: namespace,
				Key:       key,
				Value:     append([]byte(nil), value...),
				Version:   1,
				CreatedAt: now,
				UpdatedAt: now,
			}
			return tx.Create(&rec).Error
		}
		rec.Value = append([]byte(nil), value...)
		rec.Version++
		rec.UpdatedAt = now
		return tx.Save(&rec).Error
	})
}

// Get reads a value. The boolean reports whether the key existed.
func (m *Module) Get(ctx context.Context, namespace, key string) ([]byte, bool, error) {
	namespace, key, err := normaliseKVKey(namespace, key)
	if err != nil {
		return nil, false, err
	}
	db := m.Gorm()
	if db == nil {
		return nil, false, errors.New("central database is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var rec KVRecord
	if err := db.WithContext(ctx).Where("namespace = ? AND key = ?", namespace, key).Limit(1).Find(&rec).Error; err != nil {
		return nil, false, err
	}
	if rec.ID == 0 {
		return nil, false, nil
	}
	return append([]byte(nil), rec.Value...), true, nil
}

// Delete removes a key. Deleting a missing key is a no-op.
func (m *Module) Delete(ctx context.Context, namespace, key string) error {
	namespace, key, err := normaliseKVKey(namespace, key)
	if err != nil {
		return err
	}
	db := m.Gorm()
	if db == nil {
		return errors.New("central database is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return db.WithContext(ctx).Where("namespace = ? AND key = ?", namespace, key).Delete(&KVRecord{}).Error
}

// List returns every entry in namespace whose key starts with prefix, ordered
// by key. An empty prefix lists the whole namespace.
func (m *Module) List(ctx context.Context, namespace, prefix string) ([]sdk.KVItem, error) {
	namespace = strings.TrimSpace(namespace)
	if namespace == "" {
		return nil, errors.New("namespace is required")
	}
	db := m.Gorm()
	if db == nil {
		return nil, errors.New("central database is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var records []KVRecord
	q := db.WithContext(ctx).Where("namespace = ?", namespace)
	if prefix != "" {
		// Filtering in Go keeps the query portable across SQLite/PostgreSQL and
		// avoids LIKE wildcard escaping differences.
		if err := q.Order("key ASC").Find(&records).Error; err != nil {
			return nil, err
		}
	} else if err := q.Order("key ASC").Find(&records).Error; err != nil {
		return nil, err
	}
	out := make([]sdk.KVItem, 0, len(records))
	for _, rec := range records {
		if prefix != "" && !strings.HasPrefix(rec.Key, prefix) {
			continue
		}
		out = append(out, sdk.KVItem{
			Namespace: rec.Namespace,
			Key:       rec.Key,
			Value:     append([]byte(nil), rec.Value...),
			Version:   rec.Version,
			UpdatedAt: rec.UpdatedAt,
		})
	}
	return out, nil
}

func normaliseKVKey(namespace, key string) (string, string, error) {
	namespace = strings.TrimSpace(namespace)
	key = strings.TrimSpace(key)
	if namespace == "" {
		return "", "", errors.New("namespace is required")
	}
	if key == "" {
		return "", "", errors.New("key is required")
	}
	if len(namespace) > 128 {
		return "", "", errors.New("namespace is too long (max 128)")
	}
	if len(key) > 255 {
		return "", "", errors.New("key is too long (max 255)")
	}
	return namespace, key, nil
}

func openDB(driver, dsn string) (*gorm.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		dsn = DefaultDSN
	}
	var dialector gorm.Dialector
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "sqlite", "sqlite3":
		driver = "sqlite"
		if error := ensureSQLiteDir(dsn); error != nil {
			return nil, error
		}
		target := sqliteDSN(dsn)
		dialector = sqlite.Open(target)
	case "postgres", "postgresql":
		driver = "postgres"
		dialector = postgres.Open(dsn)
	default:
		return nil, fmt.Errorf("unsupported central database driver: %s", driver)
	}

	config := &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)}
	db, err := gorm.Open(dialector, config)
	if err != nil {
		return nil, fmt.Errorf("open central database (%s): %w", driver, err)
	}
	if driver == "sqlite" {
		if sqlDB, err := db.DB(); err == nil {
			// SQLite serialises writes; one connection avoids "database is locked".
			sqlDB.SetMaxOpenConns(1)
			sqlDB.SetMaxIdleConns(1)
		}
	}
	return db, nil
}

func ensureSQLiteDir(dsn string) error {
	target := dsn
	if idx := strings.Index(target, "?"); idx >= 0 {
		target = target[:idx]
	}
	if target == "" || target == ":memory:" || strings.HasPrefix(target, "file:") {
		return nil
	}
	dir := filepath.Dir(target)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

func sqliteDSN(dsn string) string {
	if dsn == ":memory:" || strings.HasPrefix(dsn, "file:") {
		return dsn
	}
	params := "_busy_timeout=10000&_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=on"
	if strings.Contains(dsn, "?") {
		return dsn + "&" + params
	}
	return dsn + "?" + params
}

func closeGormDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
