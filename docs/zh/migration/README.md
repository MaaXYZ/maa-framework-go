# v4.1.0 → v4.2.0 迁移指南

[English](../../en/migration/README.md) | 简体中文

本指南覆盖 `v4.1.0` → `v4.2.0` 的净变化。更早版本请查看对应 Git tag 下的本目录。

更新 Go 依赖：

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.2.0
```

## 1. 更换 MaaFramework 动态库

v4.2.0 新增 Browser 控制器与 HarmonyOS 设备发现能力，`Init` 现在额外要求 MaaFramework 与 MaaToolkit 动态库中提供对应符号（`MaaBrowserControllerCreate`、`MaaToolkitBrowserPage*`、`MaaToolkitHarmonyOSDevice*`）。四个动态库请整体换成同一套 MaaFramework v6.1.0-rc.1 或更新版本的发行包；沿用 v4.1.0 对应的 v6.1.0-beta.2 及更早版本的库会在 `Init` 返回 `SymbolLookupError`，只替换报错的库会继续混用版本。

这些符号在所有宿主平台都会查找，即使程序不使用浏览器或 HarmonyOS 功能。

## 2. 更新 Go 代码（仅在使用新功能时）

v4.2.0 不包含对现有公开 Go API 的破坏性变更，现有调用无需修改。以下入口为可选新增能力：

| 能力 | 入口 |
| --- | --- |
| 浏览器控制器 | `NewBrowserController`、`controller/browser` 的 `Connection`、`ConnectionMode`、`InputMethod` |
| 浏览器页面枚举 | `FindBrowserPages`、`BrowserPage` |
| HarmonyOS 设备发现 | `FindHarmonyOSDevices`、`HarmonyOSDevice` |

`FindBrowserPages` 仅支持 `Attach` 与 `Endpoint`。`Launch` 在首次连接时启动浏览器，需传入空 target ID，并在 `Destroy` 时关闭自己启动的浏览器；`Attach` 与 `Endpoint` 需要传入 `FindBrowserPages` 返回的 target ID。`NewBrowserController` 与 `FindBrowserPages` 会在调用原生代码前拒绝无效的连接模式、输入方式（包括 `InputNone`）以及含 NUL 的字符串字段。

`FindHarmonyOSDevices` 可传入 HDC 可执行文件路径，省略时自动查找；查询成功但没有在线设备时返回空切片。HDC 需自行安装。

## 3. 验证迁移

- [ ] 四个动态库换为同一套 MaaFramework v6.1.0-rc.1 或更新版本，`Init` 不再返回 `SymbolLookupError`。
- [ ] 使用浏览器或 HarmonyOS 设备发现功能时，检查新入口的调用。
- [ ] 运行 `go build ./...`、`go vet ./...` 和相关测试。
