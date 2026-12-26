# 阑山设备 (LanDevices)

基于 [MyGo](https://github.com/egoist/mygo) 原生 UI 与 [CrychicUI](https://github.com/ELY-Open-Source/CrychicUI) 组件库开发的纯 Go 跨平台桌面应用。

## 环境要求

- Go 1.27.3+（无 CGO 依赖）
- MyGo `v1.0.0-beta.15`
- CrychicUI `v1.1.1`

## 常用命令

```sh
# 开发模式（热重载）
go tool mygo dev

# 运行静态检查与无窗口视图测试
go vet ./... && go tool mygo vet . && go test ./...

# 打包构建
go tool mygo build
```
