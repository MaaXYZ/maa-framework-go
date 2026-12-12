# v4.1.0

[中文](#中文) | [English](#english)

## 中文

### 破坏性变更

- 事件详情中的原生 ID 由 `uint64` 改为 `int64`，覆盖 `ResID`、`CtrlID`、`TaskID`、`NodeID`、`RecognitionID` 和 `ActionID`；保存这些值的变量、结构体字段与 map 键需同步修改。 [@dongwlin](https://github.com/dongwlin) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 被外部停止的任务终态由失败改为 `StatusCancelled`（6000），`Status.Done()` 将其计入终态，`Status.String()` 返回 `cancelled`；用 `Failure()` 判断任务是否被停止的代码改用 `Status()` 或 `Cancelled()`。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))

### 新增功能

- 新增 iOS 设备发现与控制器：`FindIOSDevices`、`FindIOSDevicesWithOptions` 返回可枚举的设备快照和诊断，`NewIOSController` 通过 XDeviceBridge 连接设备，标志位位于 `controller/ios`。 [@MistEO](https://github.com/MistEO) ([#66](https://github.com/MaaXYZ/maa-framework-go/pull/66))
- 新增 HarmonyOS HDC 控制器 `NewHarmonyOSController` 与 `NewHarmonyOSControllerWithOptions`，截图与输入方式标志位位于 `controller/harmonyos`。 [@MistEO](https://github.com/MistEO) ([#68](https://github.com/MaaXYZ/maa-framework-go/pull/68))
- 新增 IPC 控制器 `NewIPCController` 与 Windows 子会话入口 `StartWin32ChildSessionProvider`，可用 Provider 描述符控制设备或子桌面。 [@MistEO](https://github.com/MistEO) ([#68](https://github.com/MaaXYZ/maa-framework-go/pull/68))
- 新增 `NewCustomControllerFromLibrary`，从动态库创建自定义控制器。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `controller/linux` 的截图与输入后端选择器，用于 `NewLinuxController` 的 JSON 配置。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `macos.InputGesture`，在 macOS 上以实验性后台手势操作原生 iOS 应用；需使用实现了 Gesture 的原生库，旧库接受该值后会记录未知输入方式并使输入不可用。 [@MistEO](https://github.com/MistEO) ([#69](https://github.com/MaaXYZ/maa-framework-go/pull/69))
- 新增 `Resource.UseNcnn`，在启用 NCNN 的 Android 原生构建上选择 NCNN CPU 推理。 [@MistEO](https://github.com/MistEO) ([#66](https://github.com/MaaXYZ/maa-framework-go/pull/66))
- 新增 `Resource.GetLoadDetail`，查询已完成加载的状态与错误诊断。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `Tasker.GetRecognitionImageStatus` 与 `SetRecoImageRaw`、`SetRecoImageDraws`、`SetRecoImageCacheBytes`、`SetCaptureConfig`，可查询识别图像保留状态并调整观测内容。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `GetPluginList`、`FlushPlugins` 与 `ShutdownPlugins`，可查询已加载插件、刷新输出并停用插件。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `Resource.ConfigureWeChatOCR`、`OCRParam.Engine` 与 `OCRParam.Condition`，可选择 WeChatOCR 并配置本地 SDK，或按数字型正则捕获过滤结果。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `PointMethod` 取点方式，Click、LongPress、Swipe、MultiSwipe、TouchDown、TouchMove 与 Scroll 可通过 `TargetMethod`、`BeginMethod`、`EndMethod` 指定在目标矩形内如何取点。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `BindTarget` 动作与 `ActionResult.AsBindTarget`，在 Win32 控制器上切换后续截图与输入的目标窗口；`NewWin32Controller` 可传 nil 句柄并在之后绑定。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `CustomRecognitionParam.Index`，可按顺序选取回调返回的候选结果，负索引从末尾计数。 [@MistEO](https://github.com/MistEO) ([#66](https://github.com/MaaXYZ/maa-framework-go/pull/66))
- 新增 `Context.Task` 与 `Node.Transition` 事件、`ContextTaskEventSink` / `NodeTransitionEventSink` 以及 `Tasker.OnContextTask` / `Tasker.OnNodeTransitionInContext`，事件详情补充父子任务关联与原始 JSON 子详情。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- 新增 `Job.ID` 与 `TaskJob.ID`，可直接取得原生 ID 用于详情查询。 [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))

### 问题修复

- 修复字符串列表枚举在内嵌 NUL 处截断的问题，`Resource.GetNodeList` 等列表读取现在返回完整内容。 [@MistEO](https://github.com/MistEO) ([#65](https://github.com/MaaXYZ/maa-framework-go/pull/65))
- 修复 `PostStartApp` / `PostStopApp` 接受含内嵌 NUL 的目标并只执行前缀的问题，现在提交前返回错误。 [@MistEO](https://github.com/MistEO) ([#68](https://github.com/MaaXYZ/maa-framework-go/pull/68))
- 修复 `LoadPlugin` 在未初始化或与 `Release` 并发时访问已卸载的库并崩溃的问题，现在与库生命周期串行化，不可用时返回 `ErrNotInitialized`。 [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))

### 其他变更

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.1.0
```

升级注意：四个 MaaFramework 动态库需整体升级到同一套最新的 MaaFramework 发行版。`Init` 现在在所有宿主平台都要求 iOS、HarmonyOS 与 IPC 符号存在，沿用 v4.0.0 的动态库会返回 `SymbolLookupError`。Agent 客户端与服务端需使用同一发行版的库；原生协议版本由 8 升为 9，混用会在握手时失败。

- [v4.0.0 → v4.1.0 迁移指南](https://github.com/MaaXYZ/maa-framework-go/blob/v4.1.0/docs/zh/migration/README.md)

### 贡献者

感谢本次发布的贡献者：[@dongwlin](https://github.com/dongwlin), [@MistEO](https://github.com/MistEO)。

## English

### Breaking Changes

- Native IDs in event details change from `uint64` to `int64` for `ResID`, `CtrlID`, `TaskID`, `NodeID`, `RecognitionID`, and `ActionID`; variables, struct fields, and map keys that store them must change too. by [@dongwlin](https://github.com/dongwlin) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Externally stopped tasks now end as `StatusCancelled` (6000) instead of failure, `Status.Done()` counts it as terminal, and `Status.String()` returns `cancelled`; code that uses `Failure()` to detect a stop must switch to `Status()` or `Cancelled()`. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))

### New Features

- Add iOS device discovery and control: `FindIOSDevices` and `FindIOSDevicesWithOptions` return enumerable device snapshots and diagnostics, `NewIOSController` connects through XDeviceBridge, and the flags live in `controller/ios`. by [@MistEO](https://github.com/MistEO) ([#66](https://github.com/MaaXYZ/maa-framework-go/pull/66))
- Add the HarmonyOS HDC controller through `NewHarmonyOSController` and `NewHarmonyOSControllerWithOptions`, with capture and input flags in `controller/harmonyos`. by [@MistEO](https://github.com/MistEO) ([#68](https://github.com/MaaXYZ/maa-framework-go/pull/68))
- Add the IPC controller `NewIPCController` and the Windows child-session entry `StartWin32ChildSessionProvider`, driving a device or child desktop from a Provider descriptor. by [@MistEO](https://github.com/MistEO) ([#68](https://github.com/MaaXYZ/maa-framework-go/pull/68))
- Add `NewCustomControllerFromLibrary` to create a custom controller from a dynamic library. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add screenshot and input backend selectors in `controller/linux` for the `NewLinuxController` JSON configuration. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `macos.InputGesture` for experimental background gestures in native iOS apps on macOS; it needs a native library that implements Gesture, while an older library accepts the value, logs an unknown input method, and leaves input unavailable. by [@MistEO](https://github.com/MistEO) ([#69](https://github.com/MaaXYZ/maa-framework-go/pull/69))
- Add `Resource.UseNcnn` to select NCNN CPU inference on Android native builds built with NCNN. by [@MistEO](https://github.com/MistEO) ([#66](https://github.com/MaaXYZ/maa-framework-go/pull/66))
- Add `Resource.GetLoadDetail` to query the status and error diagnostics of a completed load. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `Tasker.GetRecognitionImageStatus` plus `SetRecoImageRaw`, `SetRecoImageDraws`, `SetRecoImageCacheBytes`, and `SetCaptureConfig` to query recognition image retention and choose what observations retain. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `GetPluginList`, `FlushPlugins`, and `ShutdownPlugins` to inspect loaded plugins, flush their output, and disable them. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `Resource.ConfigureWeChatOCR`, `OCRParam.Engine`, and `OCRParam.Condition` to select WeChatOCR with a local SDK or filter results by numeric regex captures. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `PointMethod` point selection, letting Click, LongPress, Swipe, MultiSwipe, TouchDown, TouchMove, and Scroll choose how a point is picked inside the target rectangle through `TargetMethod`, `BeginMethod`, and `EndMethod`. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add the `BindTarget` action and `ActionResult.AsBindTarget` to switch the Win32 controller's target window for later capture and input; `NewWin32Controller` accepts a nil handle and binds later. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `CustomRecognitionParam.Index` to pick a callback result by position, with negative indices counting from the end. by [@MistEO](https://github.com/MistEO) ([#66](https://github.com/MaaXYZ/maa-framework-go/pull/66))
- Add `Context.Task` and `Node.Transition` events, `ContextTaskEventSink` / `NodeTransitionEventSink`, and `Tasker.OnContextTask` / `Tasker.OnNodeTransitionInContext`, with event details carrying parent-child correlation and raw JSON sub-details. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))
- Add `Job.ID` and `TaskJob.ID` to read the native ID for detail queries. by [@MistEO](https://github.com/MistEO), [@dongwlin](https://github.com/dongwlin) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))

### Fixes

- Fix string list enumeration truncating at embedded NUL bytes, so list reads such as `Resource.GetNodeList` return the full content. by [@MistEO](https://github.com/MistEO) ([#65](https://github.com/MaaXYZ/maa-framework-go/pull/65))
- Fix `PostStartApp` / `PostStopApp` accepting a target with embedded NUL and running only the prefix; they now return an error before submission. by [@MistEO](https://github.com/MistEO) ([#68](https://github.com/MaaXYZ/maa-framework-go/pull/68))
- Fix `LoadPlugin` reaching an unloaded library and crashing before initialization or during a concurrent `Release`; it now serializes with the library lifecycle and returns `ErrNotInitialized` when unavailable. by [@MistEO](https://github.com/MistEO) ([#67](https://github.com/MaaXYZ/maa-framework-go/pull/67))

### Other Changes

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.1.0
```

Upgrade note: replace all four MaaFramework libraries with one current MaaFramework release. `Init` now requires the iOS, HarmonyOS, and IPC symbols on every host platform, so libraries carried over from v4.0.0 return `SymbolLookupError`. Agent clients and servers must use libraries from the same release; the native protocol version moves from 8 to 9, and mixing them fails during the handshake.

- [v4.0.0 → v4.1.0 migration guide](https://github.com/MaaXYZ/maa-framework-go/blob/v4.1.0/docs/en/migration/README.md)

### Contributors

Thanks to [@dongwlin](https://github.com/dongwlin), [@MistEO](https://github.com/MistEO).
