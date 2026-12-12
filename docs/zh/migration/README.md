# v4.0.0 → v4.1.0 迁移指南

[English](../../en/migration/README.md) | 简体中文

本指南覆盖 `v4.0.0` → `v4.1.0` 的净变化。更早版本请查看对应 Git tag 下的本目录。

更新 Go 依赖：

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.1.0
```

## 1. 更换 MaaFramework 动态库

v4.1.0 跟踪最新的 MaaFramework 发行版，`Init` 现在要求 iOS、HarmonyOS 与 IPC 相关符号在**所有**宿主平台上存在，即使程序不使用这些控制器。四个库请整体换成同一套兼容版本；只替换报错的库会继续混用版本。缺符号时 `Init` 返回 `SymbolLookupError` 并回滚已打开的库。

这些符号是新版 MaaFramework 才加入的，因此沿用 v4.0.0 时的动态库无法直接升级。原生 Agent 协议版本同时由 8 升为 9，`AgentClient` 与 `AgentServer` 必须使用同一发行版的库，混用会在握手阶段失败。

符号存在不等于功能可用：不支持的平台上，原生库仍导出这些入口，但调用会返回失败并记录日志。例如 `StartWin32ChildSessionProvider` 在非 Windows 平台、`NewAndroidNativeController` 在非 Android 平台、以及未启用 `WITH_IPC_CONTROLLER` 构建中的 `NewIPCController`。

## 2. 修正事件详情的 ID 字段类型

事件详情里的原生 ID 统一改为 `int64`，与 `MaaId`（`int64_t`）和 Tasker 查询接口一致。此前这些字段是 `uint64`，传给 `GetRecognitionImageStatus` 等接口前必须手动转换。

| 结构体 | 字段 |
| --- | --- |
| `ResourceLoadingDetail` | `ResID` |
| `ControllerActionDetail` | `CtrlID` |
| `TaskerTaskDetail` | `TaskID` |
| `NodePipelineNodeDetail`、`NodeRecognitionNodeDetail`、`NodeActionNodeDetail` | `TaskID`、`NodeID` |
| `NodeNextListDetail` | `TaskID` |
| `NodeRecognitionDetail` | `TaskID`、`RecognitionID` |
| `NodeActionDetail` | `TaskID`、`ActionID` |
| `NodeWaitFreezesDetail` | `TaskID` |

保存 ID 的 `uint64` 变量、结构体字段和 map 键需要改为 `int64`：

```go
// v4.0.0
var ids []uint64
ids = append(ids, detail.RecognitionID)

// v4.1.0
var ids []int64
ids = append(ids, detail.RecognitionID)
```

事件详情结构体同时新增了字段，其中多数嵌入了 `ContextEventDetail`（`ContextID`、`ParentTaskID`、`TaskParent`、`Parent`、`Reason`）。使用具名字段构造字面量仍可编译，位置式字面量需要补上新字段。

## 3. 处理新的取消状态

外部停止不再把任务记为失败。`PostStop` 打断的运行中任务和队列中未开始的任务以 `StatusCancelled`（6000）结束；已经完成的任务保留原终态。

```go
// v4.0.0：靠 Failure() 区分“失败”和“被停止”
if job.Wait().Failure() {
    // 既可能是真失败，也可能是被 PostStop 打断
}

// v4.1.0
switch job.Wait().Status() {
case maa.StatusSuccess:
case maa.StatusCancelled:
case maa.StatusFailure:
}
```

受影响的判断：

- `Status.Done()` 现在把 `StatusCancelled` 也算作终态。`Job.Done()` / `TaskJob.Done()` 因此在停止后返回 true。
- `Status.String()` 对取消态返回 `"cancelled"`。
- 新增 `Status.Cancelled()`、`Job.Cancelled()`、`TaskJob.Cancelled()`。
- `TaskJob.GetDetail()` 对已取消任务正常返回，`TaskDetail.Status` 为 `StatusCancelled`。

`PostStop` 返回的 Job 本身仍以成功结束：等待它能排空任务队列，但不代表被停止的任务也成功。任务回调的终态事件名可能与详情不一致——运行时会用 `.Succeeded` 或 `.Failed` 投递取消结果，需读取 `TaskerTaskDetail.Status` 判断真实终态，不要只看事件名。

## 4. 检查事件订阅

- 新增 `EventContextTask`（`Context.Task`）与 `EventNodeTransition`（`Node.Transition`）。`Node.Transition` 不带状态后缀，只在 sink 实现 `NodeTransitionEventSink` 时投递。
- 新增 `EventStatusCancelled` 与 `Event.Cancelled()`。`Context.Task`、`Node.RecognitionNode`、`Node.ActionNode`、`Node.PipelineNode`、`Node.Recognition`、`Node.Action`、`Node.NextList` 与 `Node.WaitFreezes` 会投递 `.Cancelled`；`Tasker.Task` 仍沿用 `.Succeeded` / `.Failed` 事件名，取消结果只体现在 `TaskerTaskDetail.Status` 中。
- 新增可选接口 `ContextTaskEventSink`；`ContextEventSink` 与 `TaskerEventSink` 的方法集未变，已有实现无需修改。
- 便捷注册新增 `Tasker.OnContextTask` 与 `Tasker.OnNodeTransitionInContext`。
- `NodeNextListDetail` 新增 `ListID`、`Round`、`ListType`、`SelectedIndex`、`RecognitionID`；`NodeRecognitionDetail` 新增 `Pipeline`、`Anchor`、`RecognitionDetails`；`NodeActionDetail` 新增 `Pipeline`、`RecognitionID`、`ActionDetails`。节点详情结构体新增的 `NodeDetails` / `RecognitionDetails` / `ActionDetails` 是原始 JSON，需要时自行解码。

## 5. 更新 OCR 与其他 Pipeline 参数

`OCRParam` 新增引擎与条件字段，阈值增加显式零值表达：

| 需求 | 写法 |
| --- | --- |
| 使用框架默认阈值 | 不设置 |
| 显式阈值 | `Threshold: 0.6` |
| 显式写出零阈值（如 WeChatOCR 结果无置信度） | `Threshold: 0, EmitZeroThreshold: true` |

解码 `"threshold": 0` 会置位 `EmitZeroThreshold`，往返编码不会丢失显式零值；`Threshold` 为零且未置位时仍省略该字段。

新增的可选字段与动作，按需设置：

- `OCRParam.Engine`：`OCREngineDefault`（PPOCR）或 `OCREngineWeChatOCR`。WeChatOCR 仅支持 Windows x64 与 Linux x64，需另行安装 SDK 与微信运行时，节点还要求 `OnlyRec: false`、`Model` 为空；`Resource.ConfigureWeChatOCR` 需在提交加载前调用，`Clear` 后要重新配置，且不适用于远程 Resource。
- `OCRParam.Condition *string`：比较数字型正则捕获，例如 `"$1 < $2"`，支持 `>`、`>=`、`<`、`<=`、`==`、`!=`，不支持算术或逻辑运算；指向空字符串可清除继承来的条件。
- Click / LongPress / Swipe / MultiSwipe / TouchDown / TouchMove / Scroll 的 `TargetMethod`、`BeginMethod`、`EndMethod`，取值见 `PointMethodGaussian`、`PointMethodUniform`、`PointMethodUniformInset`、`PointMethodCenter`；默认 `Gaussian`，1×1 矩形下所有方法都取该像素。
- `ActionTypeBindTarget` / `ActBindTarget`：在 Win32 控制器上切换后续截图与输入的目标窗口。`win32.method` 省略时为 `Window`，需至少提供 `class_regex` 或 `window_regex` 之一，且只有唯一窗口匹配时才绑定；`method: "Desktop"` 选择主显示器并忽略窗口筛选。`bind_timeout` 单位为毫秒，默认 20000，填 0 只查找一次。`ActionResult.AsBindTarget()` 读取结果。
- `CustomRecognitionParam.Index`：从回调返回的候选结果中取第 N 个，负索引从末尾计数；0 视为省略，无法用它把继承来的非零索引重置为 0。

## 6. 选择新增的控制器与能力（可选）

以下入口均为新增，现有代码不受影响：

| 能力 | 入口 |
| --- | --- |
| iOS 设备发现与控制器 | `FindIOSDevices`、`FindIOSDevicesWithOptions`、`NewIOSController`，标志位在 `controller/ios` |
| HarmonyOS HDC 控制器 | `NewHarmonyOSController`、`NewHarmonyOSControllerWithOptions`，标志位在 `controller/harmonyos` |
| IPC 控制器与 Windows 子会话 | `NewIPCController`、`StartWin32ChildSessionProvider` |
| 从动态库创建自定义控制器 | `NewCustomControllerFromLibrary` |
| Linux 后端选择器 | `controller/linux` 的 `ScreencapMethod` / `InputMethod` |
| macOS 后台手势 | `macos.InputGesture`，仅触点 0，不支持滚动和仅悬停移动，需要辅助功能权限；需使用实现了 Gesture 的原生库 |
| NCNN 推理 | `Resource.UseNcnn`，需要启用 NCNN 的 Android 原生构建 |
| 资源加载诊断 | `Resource.GetLoadDetail`；失败详情在 `ResourceLoadingDetail.Errors` |
| 识别图像保留状态 | `Tasker.GetRecognitionImageStatus`（`available`、`not_captured`、`disabled`、`budget_exceeded`、`evicted`） |
| 观测开关 | `SetRecoImageRaw`、`SetRecoImageDraws`、`SetRecoImageCacheBytes`、`SetCaptureConfig` |
| 插件管理 | `GetPluginList`、`FlushPlugins`、`ShutdownPlugins` |
| Job ID 查询 | `Job.ID`、`TaskJob.ID`，失败提交返回 0 |

两个生命周期约束需要留意：

- 推理提供程序：一旦提交过任何资源加载，切换到或离开 NCNN 前必须先 `Clear`，切换回 CPU 也一样。`UseAutoExecutionProvider` 不会选择 NCNN，NCNN 加载失败也不会回退到 ONNX Runtime。
- 插件与观测设置：这些调用现在持有库生命周期锁，库未加载时返回 `ErrNotInitialized`。`ShutdownPlugins` 后原生库会保留到进程退出，需先销毁全部框架对象。

`PostStartApp` / `PostStopApp` 现在拒绝含内嵌 NUL 的目标，而不是让原生代码按 C 字符串截断后执行前缀。`BindTarget` 与随附的 Windows IPC Provider 不兼容：后者控制整个子桌面，不接受按窗口重新绑定。

HarmonyOS 控制器要求自行安装 HDC，序列号留空时仅在 `hdc list targets` 恰好返回一台设备时才会自动选择；不支持独立的触摸按下/移动/抬起与按键按下/抬起操作。IPC 连接描述符含凭据，构造控制器不会验证令牌，握手发生在 `PostConnect`。

## 7. 验证迁移

- [ ] 四个动态库换为同一套最新的 MaaFramework 发行版，`Init` 不再返回 `SymbolLookupError`。
- [ ] 事件详情中的 ID 变量改为 `int64`，检查结构体字段、map 键与函数签名。
- [ ] 停止路径分别处理成功、取消和失败，不再用 `Failure()` 判断是否被停止。
- [ ] 检查依赖 `Done()`、`Status.String()` 和任务回调终态事件名的逻辑。
- [ ] 复核 OCR 阈值与新增 Pipeline 字段的编码结果。
- [ ] 运行 `go build ./...`、`go vet ./...` 和相关测试。
