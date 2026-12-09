# HarmonyOS HDC 与 IPC 控制器

[English](../../en/guides/harmonyos-and-ipc.md) | 简体中文

请使用 MaaFramework `v6.1.0-beta.1` 或更新的兼容 SDK，原生库和后端库应来自同一套 SDK。即使当前平台或构建不支持某个后端，`maa.Init` 仍要求新入口的符号存在。缺少符号时会返回 `SymbolLookupError`。

## 连接 HarmonyOS 设备

请在桌面宿主机安装 HDC，并传入其可执行文件路径。MaaFramework 不附带 HDC。序列号留空时，仅在 `hdc list targets` 恰好返回一台设备的情况下自动选择。

```go
ctrl, err := maa.NewHarmonyOSControllerWithOptions(hdcPath, serial)
```

默认优先用 `snapshot_display` 截图，失败后回退到 `screenCap`。如需指定方式，可传入 `maa.WithHarmonyOSScreencapMethod(harmonyos.ScreencapScreenCap)` 等选项。截图和输入方式的标志位位于 `github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos`。

完整构造器 `NewHarmonyOSController` 还接受 `config` 和 `agentPath`。`config` 必须是 JSON 对象，可用空字符串表示默认值 `"{}"`。两个参数均为保留参数，不用于自定义命令模板或启动设备端代理。不支持独立的触摸按下、移动、抬起及键盘按下、抬起。参见 [原生控制方式](https://github.com/MaaXYZ/MaaFramework/blob/v6.1.0-beta.1/docs/zh_cn/2.4-控制方式说明.md#harmonyos)。

## IPC Provider 与 Windows 子桌面

已有监听中的 Provider 时，将其 JSON 连接描述传给 `maa.NewIPCController`。原生后端要求 `tcp://127.0.0.1:<port>` 端点和非空令牌。连接描述含凭据，请勿写入日志或持久化配置。构造控制器不会向 Provider 验证令牌，实际握手发生在 `PostConnect`。

在 Windows 上，`maa.StartWin32ChildSessionProvider()` 在当前用户的 RDP 子桌面启动 SDK 随附的 `MaaControllerProvider.exe`，返回 `(session, descriptor, err)`。Windows 可能弹出授权或登录提示，请勿在 UI 线程上调用。将 `descriptor` 直接传给 `maa.NewIPCController`，并在使用控制器期间保留 `session`。清理时依次销毁 Tasker、控制器和子会话。销毁子会话会停止其 Provider 并断开子桌面，子桌面中打开的应用仍会运行。参见 [原生 IPC 接口约定](https://github.com/MaaXYZ/MaaFramework/blob/v6.1.0-beta.1/docs/zh_cn/rfcs/IpcController.md)。

两个构造器都返回拥有原生句柄且尚未连接的控制器。绑定 Tasker 前请调用 `PostConnect`，检查提交错误并等待任务成功。
