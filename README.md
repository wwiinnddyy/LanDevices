# 阑山设备 (LanDevices) 客户端

基于 [MyGo](https://github.com/egoist/mygo) 原生 UI 与 [CrychicUI](https://github.com/ELY-Open-Source/CrychicUI) 组件库开发的跨平台设备管理客户端（类似系统管家 / 安全卫士，纯 Go、无 WebView / 无 CGO），并预留后续接入集控服务端的能力。

## 目录结构

- `internal/cleaner/`：跨平台垃圾清理后端（`cleaner_windows.go`、`cleaner_darwin.go`、`cleaner_linux.go`、`cleaner_other.go`、`uid_unix.go` / `uid_other.go`）
  - 安全策略：不跟随符号链接、拒绝操作文件系统根目录与用户主目录根、仅清理扫描命中的文件并移除空子目录、临时目录默认跳过 1 小时内活跃文件、Linux `/tmp` 仅处理当前 UID 所属文件
  - 开发缓存与回收站 / 废纸篓默认不勾选
- `internal/sysinfo/`：跨平台本机硬件与资源信息采集后端（Windows / Linux / macOS 分平台适配）
- `internal/app/`：客户端桌面 UI（安全体检、垃圾清理、本机信息、防护中心、软件与更新、操作日志、系统设置）

## 环境要求

- Go 1.27.3+（无 CGO 依赖）
- MyGo `v1.0.0-beta.15`
- CrychicUI `v1.1.1`

## 常用命令

```sh
# 开发模式（热重载）
go tool mygo dev

# 运行静态检查与测试
go vet ./... && go tool mygo vet ./... && go test ./...

# 跨平台编译校验
GOOS=linux GOARCH=amd64 go vet ./...
GOOS=darwin GOARCH=arm64 go vet ./...

# 仅构建可执行文件（不生成安装包）
go tool mygo build -skip-installer
```
