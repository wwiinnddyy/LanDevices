# 阑山设备 (LanDevices) 客户端

基于 [MyGo](https://github.com/egoist/mygo) 原生 UI 与 [CrychicUI](https://github.com/ELY-Open-Source/CrychicUI) 组件库开发的设备管理客户端（纯 Go，无 WebView / 无 CGO）。采用统一前端界面 + 分平台后端实现与打包策略。

## 当前已实现后端

- `internal/cleaner/`：分平台垃圾清理后端（`cleaner_windows.go`、`cleaner_darwin.go`、`cleaner_linux.go`、`cleaner_other.go`）
- `internal/sysinfo/`：分平台本机硬件与存储空间采集后端
- `internal/av/`：分平台杀毒后端：
  - **内置 ZAV**（默认，`windows/amd64` 与 `linux/amd64` 均已进程内嵌入 `zig-utils/zig-anti-virus` **`v0.5.5` MIT**：Windows 零 CGO `LazyDLL` 加载 gzip 内嵌 `zav.dll`（965 KB），Linux 零 CGO `purego` 加载 `libzav.so`（903 KB），配套内置 `landevices.zavdb.gz`（5.5 KB，含 EICAR 及官方 MIT Webshell/挖矿/后门/窃密规则）；支持热重载外部 `main.zavdb`，不含 Rust）
  - Windows 可选 **Microsoft Defender**：`MpCmdRun.exe` 快速/全盘/自定义扫描、特征库更新，以及只读 `Get-MpComputerStatus` / `Get-MpThreatDetection` 查询
- `internal/remote/`：单程序**内置**纯 Go 远程控制引擎（无外置软件、无 Rust、无 GPL）：基于 `quic-go`（QUIC + TLS 1.3 + 自签 Ed25519 证书与 SHA-256 指纹校验），默认直连端口 `52888`（无中转）；Windows 原生 GDI 抓屏 + `SendInput` 键鼠注入（零 CGO），Linux/其他平台预留独立实现；客户端内置 MyGo 原生画面视口与键鼠转发
- `internal/auth/`：**Logto** 纯 Go OIDC + PKCE（S256）桌面认证客户端（已对接 `https://auth.lincube.top` 公开 Native App，支持 JWKS **`ES384`** / `ES256` / `ES512` `id_token` 验签、`127.0.0.1:18492/callback` 本机回环回调、`/oidc/me` 资料拉取、Refresh Token 轮换与本地会话持久化 `0600`）

## 规划中的平台独立后端（当前仅完成界面预览）

- **冰点还原**（`page_freeze.go`）：
  - 当前仅做界面与状态预览，待后续从私有仓库移植 Windows（UWF / 差分还原）与 Linux（`overlayfs` / 快照回滚）各自独立实现

## 界面与视觉

- 主题：黑白灰 + 天蓝色（`#0284C7` / `#38BDF8`），跟随日夜切换
- 背景：纯 Go `ui.Painter` 绘制的大尺度斜切折面几何背景（[backdrop.go](internal/app/backdrop.go)）
- 窗口：自绘一体化顶部标题栏控制按钮 + 底部悬浮胶囊 Dock
- 图标：透明底双峰山脉 × 天蓝对勾（[resources/icon.svg](resources/icon.svg)）

## 常用命令

```sh
# 开发模式（热重载）
go tool mygo dev

# 运行静态检查与测试
go vet ./... && go tool mygo vet ./... && go test ./...

# 跨平台静态校验
GOOS=linux GOARCH=amd64 go vet ./...
GOOS=darwin GOARCH=arm64 go vet ./...

# 仅构建可执行文件（不生成安装包）
go tool mygo build -skip-installer
```

## SaaS 集控平台（`server/` + `web/`）

本仓库同时包含多租户 SaaS 集控平台（独立 Go 模块 `server/go.mod`，不影响桌面端体积）：

- **`server/`**：Go + **PostgreSQL**（`pgx/v5`，内嵌幂等 SQL 迁移）多租户后端，含组织/RBAC（`owner`/`admin`/`operator`/`viewer`）、接入令牌签发与吊销、设备注册与心跳遥测、远控直连地址目录、`FOR UPDATE SKIP LOCKED` 原子指令队列（体检/ZAV 查杀/垃圾清理/冰点/远控）、审计日志、ZAV `.zavdb` 规则库发布元数据、灵方账号 JWKS（`ES384`）校验，并内嵌 React SPA（`//go:embed`）。
- **`web/`**：Vite + React 19 + TypeScript + Tailwind CSS v4 管理控制台（黑白灰 + 天蓝色，日夜双模式，构建产物输出至 `server/internal/webdist/dist`）。
- **部署文件**：[server/Dockerfile](server/Dockerfile)、[server/docker-compose.yml](server/docker-compose.yml)、[server/.env.example](server/.env.example)。

```sh
# 1. 构建前端并输出至 Go 嵌入目录
cd web && pnpm install && pnpm build

# 2. 后端测试与单二进制构建
cd ../server && go vet ./... && go test ./... && go build -o bin/landevices-server ./cmd/server
```
