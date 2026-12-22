# central-database — 中心数据库模块（参考实现）

一个**中心组件**示例模块：`type: central`、`scope: global`、`default_global: true`，默认作为全局模块可用。
它把所有元数据声明在 `module.yaml` 中，Go 实现只负责生命周期与数据库能力。

## 文件

| 文件 | 说明 |
|------|------|
| `module.yaml` | 模块注册与元数据（唯一事实来源，被 `//go:embed` 内嵌） |
| `module.go` | 实现 `sdk.Module` 与 `sdk.CentralDatabase` |
| `module_test.go` | 元数据默认全局、注册表加载、KV 存取与共享连接测试 |

## 能力

- **连接管理**：`New()` 按配置打开 SQLite/PostgreSQL；`NewWithDB(db)` 复用宿主 `*gorm.DB`，`Stop` 不关闭宿主连接。
- **命名空间键值存储**（表 `module_kv`）：
  - `Put(ctx, namespace, key, value)`：不存在则创建，存在则更新并递增 `version`
  - `Get(ctx, namespace, key) ([]byte, bool, error)`
  - `Delete(ctx, namespace, key)`：幂等
  - `List(ctx, namespace, prefix) ([]sdk.KVItem, error)`：按 key 排序、前缀过滤
- **SQL 访问**：`DB() any`（实际为 `*gorm.DB`）/ `Gorm() *gorm.DB`，供需要关系表的模块复用。
- **健康检查**：`Ping(ctx)` / `Health(ctx)`。

## 配置（`module.yaml` → `config_schema`）

| 键 | 类型 | 默认 | 说明 |
|----|------|------|------|
| `driver` | select: `sqlite` / `postgres` | `sqlite` | 独立运行时生效；复用宿主连接时自动采用宿主驱动 |
| `dsn` | text | `data/central-database.db` | SQLite 文件路径或 PostgreSQL DSN |

## 作为全局服务使用

宿主启动时会扫描 `module.modules_dir`（默认 `example`），把本模块绑定到宿主数据库连接并注册服务
`sdk.CentralDatabaseService`（`"central-database"`）。其它模块：

```go
db, err := sdk.ResolveCentralDatabase(env)
if err != nil {
	return err
}
if err := db.Put(ctx, "my-module", "greeting", []byte("hello")); err != nil {
	return err
}
items, err := db.List(ctx, "my-module", "")
```

## 独立运行（测试 / 嵌入其它程序）

```go
reg := sdk.NewRegistry()
reg.Register(centraldatabase.New())
reg.SetModuleConfig(centraldatabase.ModuleID, map[string]any{
	"driver": "sqlite",
	"dsn":    "data/central-database.db",
})
if err := reg.StartAll(ctx); err != nil { /* ... */ }
defer reg.StopAll(ctx)
db, _ := sdk.ResolveCentralDatabase(reg.Environment())
```

## HTTP 目录接口

登录后可访问：

- `GET /api/v1/modules?default_global=true`
- `GET /api/v1/modules/central-database`
- `GET /api/v1/modules/health`
