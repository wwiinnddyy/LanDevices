# 阑山设备 (LanDevices) 客户端

基于 [MyGo](https://github.com/egoist/mygo) 原生 UI 与 [CrychicUI](https://github.com/ELY-Open-Source/CrychicUI) 组件库开发的设备管理客户端（纯 Go，无 WebView / 无 CGO）。采用统一前端界面 + 分平台后端实现与打包策略。

## 当前已实现后端

- `internal/cleaner/`：分平台垃圾清理后端（`cleaner_windows.go`、`cleaner_darwin.go`、`cleaner_linux.go`、`cleaner_other.go`）
- `internal/sysinfo/`：分平台本机硬件与存储空间采集后端
- `internal/remote/`：**CrossDesk**（`kunkundi/crossdesk` `v1.7.13-4-20261221`，C++ / MiniRTC，GPL-3.0）独立进程 sidecar 适配器：自动发现 `sidecar/crossdesk/` / 系统安装目录 / `PATH`、只读解析 `config.ini`、支持 `--device-status` / `--device-set-turn off` / `--device-set-server` / stdin 写入密码、IPv4/IPv6/mDNS 直连地址校验（默认端口 `52888`，暂不启用中转）
- `internal/auth/`：**Logto** OIDC 账户接口与配置校验层（`ValidateConfig` 推导 `/oidc/*` 端点并校验回环回调地址），待填入 Logto 域名与 App ID 后接入浏览器 PKCE 登录流程

## 规划中的平台独立后端（当前仅完成界面预览）

- **病毒查杀**（`page_antivirus.go`）：
  - Windows：计划接入系统原生 **Microsoft Defender**
  - Linux：计划内置 Zig 编写的 **`zav`**（`zig-utils/zig-anti-virus`），不引入 Rust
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
