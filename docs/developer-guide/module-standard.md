# 模块结构标准（module.yaml）与 SDK 快速开发

> 本文档定义 E-SP-Line2 的通用**模块标准**：模块目录长什么样、`module.yaml` 如何注册与校验元数据、
> 中心组件（central module）如何默认作为全局模块使用，以及如何用 `pkg/sdk` 在几分钟内写出一个新模块。
>
> 参考实现：`example/central-database/`（中心数据库模块）。
> 接入器（adapter）仍使用 `adapters/<platform>/adapter.yaml`，两者可以并存；`adapter.yaml` 偏向进程接入，
> `module.yaml` 面向可复用的全局/中心/插件组件。

## 1. 模块目录结构标准

每个模块一个独立目录，模块目录必须位于模块根目录（默认 `example/`，可由 `module.modules_dir` 配置）下一级：

```
example/
└── central-database/
    ├── module.yaml          # 必需：唯一的注册与元数据来源
    ├── module.go            # Go 实现（实现 sdk.Module，嵌入式 //go:embed module.yaml）
    ├── module_test.go       # 模块自测
    └── README.md            # 使用说明（推荐）
```

标准约定：

| 约定 | 说明 |
|------|------|
| 一目录一模块 | 模块根目录下的每个直接子目录最多包含一个 `module.yaml`；没有 `module.yaml` 的目录会被忽略 |
| `module.yaml` 是唯一事实来源 | ID、名称、版本、类型、作用域、依赖、配置项 schema 只在 YAML 中声明，Go 代码不得另写一份 |
| ID 全局唯一 | `metadata.id` 使用小写 kebab-case（`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`），跨目录重复会报错 |
| 实现自包含 | Go 实现通过 `//go:embed module.yaml` 内嵌元数据，脱离源码目录也能独立构造模块 |
| 可测试 | 每个模块自带测试，覆盖元数据、生命周期与对外能力 |
| 可文档化 | 模块目录的 `README.md` 说明配置项、提供的服务与调用示例 |

## 2. `module.yaml` 字段规则

顶层结构与 Kubernetes 风格一致：`apiVersion` / `kind` / `metadata` / `spec`。

```yaml
apiVersion: esp-line2/v1
kind: Module

metadata:
  id: central-database
  name: 中心数据库模块
  version: 1.0.0
  description: 为全局模块提供共享的中心数据库连接、事务与命名空间键值存储
  author: E-SP-Line2
  license: MIT
  icon: "🗄️"
  tags: [database, core, global]

spec:
  type: central
  scope: global
  default_global: true
  priority: 100
  entry: go:github.com/e-spl/e-sp-line2/example/central-database
  provides:
    - central-database
  requires: []
  capabilities: [kv, sql, transaction]
  config_schema:
    driver:
      label: 数据库驱动
      type: select
      options: [sqlite, postgres]
      default: sqlite
      help: 嵌入了宿主数据库连接时忽略此项
```

### 顶层字段

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `apiVersion` | string | 是 | 当前仅支持 `esp-line2/v1` |
| `kind` | string | 是 | 固定为 `Module` |
| `metadata` | map | 是 | 模块身份信息，见下表 |
| `spec` | map | 是 | 行为、作用域、依赖与配置 schema，见下表 |

### `metadata`

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `id` | string | 是 | 模块唯一 ID，小写 kebab-case |
| `name` | string | 是 | 显示名称 |
| `version` | string | 是 | 语义化版本（如 `1.0.0`、`1.2.3-beta.1`） |
| `description` | string | 是 | 模块用途说明 |
| `author` / `license` / `homepage` | string | 否 | 作者、协议、主页 |
| `icon` | string | 否 | 图标（emoji 或路径） |
| `tags` | list | 否 | 标签；自动去空白、去重 |

### `spec`

| 字段 | 类型 | 必填 | 默认 | 说明 |
|------|------|------|------|------|
| `type` | string | 是 | — | `central`（中心组件）、`plugin`（可选扩展）、`adapter`（平台接入） |
| `scope` | string | 否 | `global` | `global`（进程内共享单实例）或 `instance`（按实例物化） |
| `default_global` | bool | 否 | `central` 为 `true`，其它为 `false` | 是否无需显式激活即可作为全局模块使用 |
| `priority` | int | 否 | `0` | 启动顺序，**数值越大越先启动**，停止时逆序；同优先级按 ID 升序 |
| `entry` | string | 是 | — | 实现入口标识，推荐 `go:<import path>` |
| `provides` | list | 否 | — | 提供的服务名（模块通过 `Environment.Services.Provide` 注册） |
| `requires` | list | 否 | — | 依赖的模块 ID；启动前校验必须已注册，不可依赖自身 |
| `capabilities` | list | 否 | — | 能力标签（自动去重） |
| `config_schema` | map | 否 | `{}` | 配置项定义；默认值会注入模块运行环境 |
| `compatibility` | string | 否 | — | 兼容性说明 |
| `deprecated` / `deprecation_message` | bool/string | 否 | `false` / — | 弃用标记与提示 |

### `config_schema` 配置项

每个键是配置名（小写 snake_case，`^[a-z][a-z0-9_]*$`）：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `label` | string | 否 | 表单显示名 |
| `type` | string | 否 | `text`（默认）/ `password` / `number` / `boolean` / `select` |
| `required` | bool | 否 | 是否必填 |
| `placeholder` | string | 否 | 输入占位提示 |
| `help` | string | 否 | 帮助文字 |
| `default` | any | 否 | 默认值 |
| `options` | list | `select` 必填 | 可选项 |

## 3. 中心组件与「默认全局模块」

`type: central` 的模块（例如中心数据库）有明确的语义：

- **中心组件**：进程内单例，通常承载数据库、缓存、事件总线等共享基础设施；
- **始终全局**：`scope` 只能是 `global`；若写 `instance` 会在校验阶段报错；
- **默认全局可用**：`default_global` 省略时自动为 `true`，`Registry.DefaultGlobal()` 直接返回它；
- **高优先级启动**：约定使用较大 `priority`（参考值 `100`），保证依赖它的模块启动时服务已就绪；
- **通过服务注册表共享**：在 `Init` 中调用 `env.Services.Provide(服务名, 实例)`，其它模块用
  `env.Services.Get(服务名)` 获取，不直接互相 import。

`Scope` 与 `DefaultGlobal` 的组合约束：

| type | scope | default_global | 结果 |
|------|-------|----------------|------|
| `central` | 省略 | 省略 | 归一化为 `scope: global`、`default_global: true` |
| `central` | `instance` | 任意 | 校验失败 |
| 非 `central` | `instance` | `true` | 校验失败 |
| 非 `central` | 省略 | 省略 | 归一化为 `scope: global`、`default_global: false` |

## 4. SDK 快速开发（`pkg/sdk`）

模块只需要依赖公共包 `github.com/e-spl/e-sp-line2/pkg/sdk`，不要 import `internal/`。

### 4.1 核心类型

| 符号 | 用途 |
|------|------|
| `sdk.Metadata` / `ConfigField` | `module.yaml` 的强类型表示 |
| `sdk.ParseMetadata` / `LoadMetadata` / `LoadMetadataFromDir` | 解析并校验 YAML（一次返回全部 `ValidationErrors`） |
| `sdk.Module` | 生命周期接口：`Metadata / Init / Start / Stop / Health` |
| `sdk.BaseModule` + `sdk.Hooks` | 带空实现的基类，嵌入后只覆写关心的方法 |
| `sdk.Define(meta).OnInit(...).OnStart(...).Build()` | 函数式 Builder，原型/简单模块零样板 |
| `sdk.Registry` | 扫描 `module.yaml`、注册/绑定实现、依赖校验、按优先级启停、健康状态 |
| `sdk.Environment` | 模块运行环境：合并后的配置、日志、共享 `Services`、`WorkDir` |
| `sdk.ServiceRegistry` | 命名服务注册表，`Provide / Set / Get / MustGet / Has / Remove / Names` |
| `sdk.CentralDatabase` + `sdk.ResolveCentralDatabase` | 中心数据库公开契约与解析助手 |

### 4.2 最小模块（约 15 行）

1. 新建 `example/hello/module.yaml`：

```yaml
apiVersion: esp-line2/v1
kind: Module
metadata:
  id: hello
  name: Hello
  version: 1.0.0
  description: Minimal SDK module
spec:
  type: plugin
  entry: go:example.com/hello
  config_schema:
    greeting:
      type: text
      default: hello
```

2. 新建 `example/hello/module.go`：

```go
package hello

import (
	"context"
	_ "embed"

	"github.com/e-spl/e-sp-line2/pkg/sdk"
)

//go:embed module.yaml
var moduleYAML []byte

func New() sdk.Module {
	return sdk.Define(sdk.MustParseMetadata(moduleYAML)).
		OnStart(func(ctx context.Context) error { return nil }).
		OnHealth(func(ctx context.Context) sdk.HealthStatus { return sdk.Healthy("ok") }).
		Build()
}
```

3. 在宿主（或测试）中注册并启动：

```go
reg := sdk.NewRegistry()
reg.LoadDir("example")        // 扫描所有 module.yaml
reg.Register(hello.New())     // 绑定实现（YAML 已加载时等价于 Bind）
reg.SetModuleConfig("hello", map[string]any{"greeting": "hi"})
if err := reg.StartAll(ctx); err != nil { /* ... */ }
defer reg.StopAll(ctx)
```

`Registry.StartAll` 会自动完成：依赖校验 → 按 `priority` 降序 `Init`（传入按 `module.yaml` 默认值 + 宿主覆盖合并后的 `Environment`）→ `Start`；任一步失败会回滚已经启动的模块并记录 `failed` 状态与错误。`StopAll` 按逆序停止。

### 4.3 需要共享服务时

```go
// 提供方（例如中心模块）
func (m *Module) init(ctx context.Context, env *sdk.Environment) error {
	return env.Services.Provide("my-service", m)
}

// 使用方
svc, ok := env.Services.Get("my-service")
if !ok { return errors.New("my-service not ready") }
```

### 4.4 生命周期与健康

```
registered ──Init──► initialized ──Start──► started ──Stop──► stopped
                         │                     │
                         └──── error ──────────┴──► failed
```

- `Init`：打开连接、迁移表结构、`Provide` 服务；
- `Start`：连通性检查/注册监听；
- `Stop`：释放自有资源（不要关闭宿主注入的连接）；
- `Health`：返回 `sdk.Healthy(msg)` / `sdk.Unhealthy(msg)`，注册表会在 API 中实时刷新。

## 5. 参考实现：中心数据库模块（`example/central-database`）

- 元数据：`example/central-database/module.yaml`（`type: central`、`scope: global`、`default_global: true`、`priority: 100`）；
- 实现：`example/central-database/module.go`，实现 `sdk.Module` 与 `sdk.CentralDatabase`；
- 能力：
  - `Driver() / DB() / Ping()` 基础连接信息；
  - `Put / Get / Delete / List`：按 `namespace` 隔离的键值存储，表 `module_kv`，更新自动递增 `version`；
  - 共享连接模式 `NewWithDB(db)`：复用宿主 `*gorm.DB`，`Stop` 不关闭宿主连接；
  - 独立模式 `New()`：按配置 `driver`（`sqlite`/`postgres`）与 `dsn` 自行建连，SQLite 自动创建父目录并启用 WAL / busy_timeout / foreign_keys。
- 宿主集成：服务启动时扫描 `module.modules_dir`（默认 `example`），把中心数据库绑定到宿主数据库连接并作为全局服务启动；
  其它模块通过 `sdk.ResolveCentralDatabase(env)` 获取。
- 只读 API（需登录）：
  - `GET /api/v1/modules`、`GET /api/v1/modules?scope=global`、`GET /api/v1/modules?default_global=true`
  - `GET /api/v1/modules/:id`
  - `GET /api/v1/modules/health`

### 在其它模块中使用中心数据库

```go
db, err := sdk.ResolveCentralDatabase(env)
if err != nil { return err }
if err := db.Put(ctx, "my-module", "state", []byte(`{"ok":true}`)); err != nil { return err }
raw, found, err := db.Get(ctx, "my-module", "state")
// 需要关系表时：
gormDB := db.DB().(*gorm.DB)
```

## 6. 校验与错误

- `ParseMetadata` / `LoadMetadata` 会同时收集所有 `ValidationErrors`，每个错误带字段路径（如 `spec.config_schema.driver.type`）；
- `Registry.LoadDir` 遇到重复 ID、非法 YAML、校验失败会立即返回带文件路径的错误；
- `Registry.StartAll` 在依赖缺失时返回 `sdk.ErrMissingDependency`，在模块未绑定实现时 `Resolve` 返回 `sdk.ErrModuleNotBound`；
- 新增模块后可运行：

```bash
go test ./pkg/sdk/... ./example/...
go test ./...
```

## 7. 新增模块检查清单

- [ ] `example/<id>/module.yaml` 必填字段完整，`id` 全局唯一
- [ ] 中心组件写 `type: central`，确认默认全局行为与 `priority`
- [ ] Go 实现内嵌 `module.yaml` 并实现 `sdk.Module`（或使用 `sdk.Define` Builder）
- [ ] 通过 `Environment.Services.Provide` 暴露能力，不跨模块直接引用具体实现
- [ ] `Stop` 只释放自己创建的资源
- [ ] 补充模块测试与 `README.md`
