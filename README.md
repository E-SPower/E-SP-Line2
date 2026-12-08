# E-SP-Line2

平台化接入器管理系统 - Platform Adapter Management System

## 推荐搭配LangBot使用

















## 快速开始

### 环境要求

- Go 1.22+
- Node.js 18+
- pnpm 或 npm
- Redis (可选)

### 两种运行形态

| 形态 | 说明 | 命令 |
| --- | --- | --- |
| **网页版**（默认） | 后端只提供 API，前端由独立静态服务 + 反代 `/api`、`/ws` | `make run` |
| **桌面窗口版**（编译后） | 前端内嵌进二进制，启动即弹出原生窗口 | `make build-desktop` |

> 桌面窗口版使用原生 WebView（Windows: WebView2 / Linux: WebKitGTK），
> 编译依赖与跨平台打包详见 [编译指南](docs/BUILD.md)。

### 后端启动

```bash
# 安装依赖
make deps

# 运行服务
make run
```

后端服务将在 `http://localhost:8080` 启动。

### 前端启动

```bash
cd web

# 安装依赖
pnpm install

# 启动开发服务器
pnpm dev
```

前端开发服务器将在 `http://localhost:3000` 启动。

# License

本项目采用 混合协议 开源，因此使用本项目时，你需要注意以下几点：

- 第三方库代码或修改部分遵循其原始开源许可.
- 本项目获取部分项目授权而不受部分约束
- 项目其余逻辑代码采用本仓库开源许可.

本仓库仅用于提高易用性，实现消息推送类功能，此外，严禁任何项目未经仓库主作者授权基于 ESPL-2 代码开发。使用请遵守当地法律法规，由此造成的问题由使用者和提供违规使用教程者负责，``估计你也联系不上``。

## 联系方式

暂不与项目任何问题以及有关事务进行联系

不保留任何联系方式

## 特别感谢

大大[CV牢猫](https://github.com/cv-cat)的部分项目提供的思路
