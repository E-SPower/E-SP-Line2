# example — 模块示例与标准参考

本目录是 `module.yaml` 模块标准与 `pkg/sdk` 快速开发的参考实现集合，同时作为服务端默认的模块扫描根目录
（`module.modules_dir: "example"`）。

| 模块 | 类型 | 说明 |
|------|------|------|
| [`central-database`](./central-database/README.md) | `central`（默认全局） | 中心数据库模块：共享连接 + 命名空间键值存储 + SQL 访问 |

- 模块标准与字段规则：[`docs/developer-guide/module-standard.md`](../docs/developer-guide/module-standard.md)
- SDK：`pkg/sdk`
- 验证：

```bash
go test ./pkg/sdk/... ./example/...
```
