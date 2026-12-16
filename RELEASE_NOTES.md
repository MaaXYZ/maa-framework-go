# v4.2.0

[中文](#中文) | [English](#english)

## 中文

### 新增功能

- 新增 `NewBrowserController` 与 `controller/browser` 的 `Connection`、`ConnectionMode`、`InputMethod`，支持 `Attach`、`Endpoint` 与 `Launch` 三种连接方式，以及鼠标或触摸输入。 [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#71](https://github.com/MaaXYZ/maa-framework-go/pull/71))
- 新增 `FindBrowserPages` 与 `BrowserPage`，枚举 `Attach` 或 `Endpoint` 连接可用的 HTTP(S) 页面；Chrome 可能要求用户授权。 [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#71](https://github.com/MaaXYZ/maa-framework-go/pull/71))
- 新增 `FindHarmonyOSDevices` 与 `HarmonyOSDevice`，可指定 HDC 可执行文件或自动查找，返回在线设备的名称、HDC 路径与序列号、截图与输入方式及配置；没有在线设备时返回空切片。 [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#71](https://github.com/MaaXYZ/maa-framework-go/pull/71))

### 其他变更

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.2.0
```

升级注意：四个 MaaFramework 动态库需整体升级到同一套 v6.1.0-rc.1 或更新版本的 MaaFramework 发行包。`Init` 现在额外要求 `MaaBrowserControllerCreate`、`MaaToolkitBrowserPage*` 与 `MaaToolkitHarmonyOSDevice*` 符号，沿用 v4.1.0 时的 v6.1.0-beta.2 及更早版本的库会返回 `SymbolLookupError`。

- [v4.1.0 → v4.2.0 迁移指南](https://github.com/MaaXYZ/maa-framework-go/blob/v4.2.0/docs/zh/migration/README.md)

### 贡献者

感谢本次发布的贡献者：[@dongwlin](https://github.com/dongwlin), [@MistEO](https://github.com/MistEO)。

## English

### New Features

- Add `NewBrowserController` and the `Connection`, `ConnectionMode`, and `InputMethod` configuration in `controller/browser`, supporting `Attach`, `Endpoint`, and `Launch` connection modes plus mouse or touch input. by [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#71](https://github.com/MaaXYZ/maa-framework-go/pull/71))
- Add `FindBrowserPages` and `BrowserPage` to enumerate HTTP(S) pages available through `Attach` or `Endpoint`; Chrome may ask the user for authorization. by [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#71](https://github.com/MaaXYZ/maa-framework-go/pull/71))
- Add `FindHarmonyOSDevices` and `HarmonyOSDevice` to accept an HDC executable or search automatically, returning each online device's name, HDC path and serial, capture and input methods, and configuration; return an empty slice when there are no online devices. by [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#71](https://github.com/MaaXYZ/maa-framework-go/pull/71))

### Other Changes

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.2.0
```

Upgrade note: replace all four MaaFramework libraries with one MaaFramework v6.1.0-rc.1 or newer release. `Init` now also requires `MaaBrowserControllerCreate`, `MaaToolkitBrowserPage*`, and `MaaToolkitHarmonyOSDevice*`; libraries from v6.1.0-beta.2 or earlier return `SymbolLookupError`.

- [v4.1.0 → v4.2.0 migration guide](https://github.com/MaaXYZ/maa-framework-go/blob/v4.2.0/docs/en/migration/README.md)

### Contributors

Thanks to [@dongwlin](https://github.com/dongwlin), [@MistEO](https://github.com/MistEO).
