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

两个构造器都返回拥有原生句柄且尚未连接的控制器。绑定 Tasker 或提交操作前请调用 `PostConnect`，检查提交错误并等待任务成功。IPC 的功能标志由 Provider 在握手中通告，决定输入方式与坐标换算，Go 端无需设置。随附的 Windows Provider 控制整个子桌面，不支持 `BindTarget`。参见 [上游 IPC 指南](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/2.5-IPC控制器.md)。

### 在子会话中启动或停止应用

连接成功后，将 Windows 命令行传给 `PostStartApp`。建议使用可执行文件的绝对路径，路径包含空格时用双引号括起来。

```go
command := `"C:\Program Files\Example\Example.exe" --windowed`
job, err := ctrl.PostStartApp(command)
if err != nil {
	return err // 请求未提交。
}
if status := job.Wait().Status(); !status.Success() {
	return fmt.Errorf("启动应用失败（%s）", status)
}
```

启动成功不代表窗口已经就绪，请在任务中等待应用界面。停止时调用 `ctrl.PostStopApp("Example.exe")`，同样检查提交错误和任务状态。停止只传可执行文件名。随附的 Provider 可能停止多个同名进程，但仅限其所在的 Windows 会话。

在 Go 类型化流水线中，`maa.ActStartApp(command)` 和 `maa.ActStopApp("Example.exe")` 会把同样的值写入动作的 `package` 字段，用 `NewNode(...).SetAction(...)` 设置到相应节点即可。若使用外部 Provider，请按它定义的格式传入启停参数。
