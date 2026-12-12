# v4.0.0 → v4.1.0 migration guide

English | [简体中文](../../zh/migration/README.md)

This guide covers the net changes from `v4.0.0` to `v4.1.0`. For earlier versions, see this directory at the corresponding Git tag.

Update the Go dependency:

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.1.0
```

## 1. Replace the MaaFramework shared libraries

v4.1.0 tracks the latest MaaFramework release. `Init` now requires the iOS, HarmonyOS, and IPC symbols to exist on **every** host platform, even when a program does not use those controllers. Replace all four libraries with one compatible set; patching only the library named in an error keeps versions mixed. A missing symbol makes `Init` return `SymbolLookupError` and roll back the libraries it opened.

Those symbols were added in a newer MaaFramework release, so the libraries used with v4.0.0 cannot be carried over. The native agent protocol version also moves from 8 to 9, so `AgentClient` and `AgentServer` must use libraries from the same release; mixing them fails during the handshake.

A resolved symbol does not mean the feature works: on unsupported platforms the native library still exports the entry point but fails the call and logs a message. Examples are `StartWin32ChildSessionProvider` off Windows, `NewAndroidNativeController` off Android, and `NewIPCController` in builds without `WITH_IPC_CONTROLLER`.

## 2. Fix event detail ID field types

Native IDs in event details are now `int64`, matching `MaaId` (`int64_t`) and the Tasker query APIs. These fields were `uint64` before, so callers had to convert before passing them to `GetRecognitionImageStatus` and similar calls.

| Struct | Fields |
| --- | --- |
| `ResourceLoadingDetail` | `ResID` |
| `ControllerActionDetail` | `CtrlID` |
| `TaskerTaskDetail` | `TaskID` |
| `NodePipelineNodeDetail`, `NodeRecognitionNodeDetail`, `NodeActionNodeDetail` | `TaskID`, `NodeID` |
| `NodeNextListDetail` | `TaskID` |
| `NodeRecognitionDetail` | `TaskID`, `RecognitionID` |
| `NodeActionDetail` | `TaskID`, `ActionID` |
| `NodeWaitFreezesDetail` | `TaskID` |

Change `uint64` variables, struct fields, and map keys that store IDs to `int64`:

```go
// v4.0.0
var ids []uint64
ids = append(ids, detail.RecognitionID)

// v4.1.0
var ids []int64
ids = append(ids, detail.RecognitionID)
```

Event detail structs also gained fields, most of them through an embedded `ContextEventDetail` (`ContextID`, `ParentTaskID`, `TaskParent`, `Parent`, `Reason`). Named-field literals still compile; positional literals need the new fields.

## 3. Handle the new cancelled status

An external stop no longer records a task as failed. Running tasks interrupted by `PostStop` and queued tasks that never started end as `StatusCancelled` (6000); tasks that already completed keep their terminal status.

```go
// v4.0.0: Failure() cannot separate a real failure from PostStop
if job.Wait().Failure() {
    // either a real failure or an interrupted task
}

// v4.1.0
switch job.Wait().Status() {
case maa.StatusSuccess:
case maa.StatusCancelled:
case maa.StatusFailure:
}
```

What changes for existing checks:

- `Status.Done()` now treats `StatusCancelled` as terminal, so `Job.Done()` / `TaskJob.Done()` return true after a stop.
- `Status.String()` returns `"cancelled"` for the new status.
- `Status.Cancelled()`, `Job.Cancelled()`, and `TaskJob.Cancelled()` are new.
- `TaskJob.GetDetail()` returns normally for a cancelled task, with `TaskDetail.Status` set to `StatusCancelled`.

The Job returned by `PostStop` still ends successfully: waiting on it drains the task queue, but it does not mean the stopped tasks succeeded. A terminal task callback may also carry a name that disagrees with the detail — the runtime can deliver cancellation under `.Succeeded` or `.Failed`, so read `TaskerTaskDetail.Status` for the authoritative state instead of the event name alone.

## 4. Review event subscriptions

- `EventContextTask` (`Context.Task`) and `EventNodeTransition` (`Node.Transition`) are new. `Node.Transition` has no status suffix and is only delivered when the sink implements `NodeTransitionEventSink`.
- `EventStatusCancelled` and `Event.Cancelled()` are new. `Context.Task`, `Node.RecognitionNode`, `Node.ActionNode`, `Node.PipelineNode`, `Node.Recognition`, `Node.Action`, `Node.NextList`, and `Node.WaitFreezes` deliver `.Cancelled`; `Tasker.Task` keeps the `.Succeeded` / `.Failed` names and reports cancellation only through `TaskerTaskDetail.Status`.
- `ContextTaskEventSink` is a new optional interface; `ContextEventSink` and `TaskerEventSink` keep their method sets, so existing implementations need no change.
- `Tasker.OnContextTask` and `Tasker.OnNodeTransitionInContext` are new convenience registrations.
- `NodeNextListDetail` gained `ListID`, `Round`, `ListType`, `SelectedIndex`, and `RecognitionID`; `NodeRecognitionDetail` gained `Pipeline`, `Anchor`, and `RecognitionDetails`; `NodeActionDetail` gained `Pipeline`, `RecognitionID`, and `ActionDetails`. The node detail structs expose `NodeDetails` / `RecognitionDetails` / `ActionDetails` as raw JSON for callers that decode them.

## 5. Update OCR and other Pipeline parameters

`OCRParam` gains engine and condition fields, and thresholds can now express an explicit zero:

| Need | Form |
| --- | --- |
| Framework default threshold | Leave unset |
| Explicit threshold | `Threshold: 0.6` |
| Explicitly emit zero (for example WeChatOCR results without confidence) | `Threshold: 0, EmitZeroThreshold: true` |

Decoding `"threshold": 0` sets `EmitZeroThreshold`, so an explicit zero survives a round trip; a zero `Threshold` without the flag is still omitted.

New optional fields and actions, set when needed:

- `OCRParam.Engine`: `OCREngineDefault` (PPOCR) or `OCREngineWeChatOCR`. WeChatOCR runs on Windows x64 and Linux x64 only, needs a separately installed SDK and WeChat runtime, and requires `OnlyRec: false` with an empty `Model`; call `Resource.ConfigureWeChatOCR` before posting loads, reconfigure it after `Clear`, and note it does not apply to remote resources.
- `OCRParam.Condition *string`: compares numeric regex captures such as `"$1 < $2"`, supporting `>`, `>=`, `<`, `<=`, `==`, and `!=` without arithmetic or logic operators; a pointer to an empty string clears an inherited condition.
- `TargetMethod`, `BeginMethod`, and `EndMethod` on Click / LongPress / Swipe / MultiSwipe / TouchDown / TouchMove / Scroll, with values `PointMethodGaussian`, `PointMethodUniform`, `PointMethodUniformInset`, and `PointMethodCenter`; the default is `Gaussian`, and every method picks the only pixel of a 1×1 rectangle.
- `ActionTypeBindTarget` / `ActBindTarget`: switches the Win32 controller's target window for later capture and input. `win32.method` defaults to `Window`, which needs at least one of `class_regex` or `window_regex` and binds only when exactly one window matches; `method: "Desktop"` selects the primary display and ignores the filters. `bind_timeout` is in milliseconds, defaults to 20000, and 0 searches once. `ActionResult.AsBindTarget()` reads the result.
- `CustomRecognitionParam.Index`: selects the Nth result returned by the callback, with negative indices counting from the end; zero is omitted, so it cannot reset an inherited nonzero index to 0.

## 6. Adopt the new controllers and capabilities (optional)

Everything below is new, so existing code is unaffected:

| Capability | Entry points |
| --- | --- |
| iOS discovery and controller | `FindIOSDevices`, `FindIOSDevicesWithOptions`, `NewIOSController`, with flags in `controller/ios` |
| HarmonyOS HDC controller | `NewHarmonyOSController`, `NewHarmonyOSControllerWithOptions`, with flags in `controller/harmonyos` |
| IPC controller and Windows child session | `NewIPCController`, `StartWin32ChildSessionProvider` |
| Custom controller from a dynamic library | `NewCustomControllerFromLibrary` |
| Linux backend selectors | `controller/linux` `ScreencapMethod` / `InputMethod` |
| macOS background gestures | `macos.InputGesture`, contact 0 only, no scrolling or hover-only movement, requires Accessibility permission; needs a native library that implements Gesture |
| NCNN inference | `Resource.UseNcnn`, requires an Android native build with NCNN enabled |
| Resource load diagnostics | `Resource.GetLoadDetail`; failures appear in `ResourceLoadingDetail.Errors` |
| Recognition image retention | `Tasker.GetRecognitionImageStatus` (`available`, `not_captured`, `disabled`, `budget_exceeded`, `evicted`) |
| Observation switches | `SetRecoImageRaw`, `SetRecoImageDraws`, `SetRecoImageCacheBytes`, `SetCaptureConfig` |
| Plugin management | `GetPluginList`, `FlushPlugins`, `ShutdownPlugins` |
| Job ID queries | `Job.ID`, `TaskJob.ID`, both zero after a failed submission |

Two lifetime rules need attention:

- Inference provider: once any resource load has been submitted, call `Clear` before switching to or from NCNN, including switching back to CPU. `UseAutoExecutionProvider` never selects NCNN, and NCNN does not fall back to ONNX Runtime when a model fails to load.
- Plugins and observation settings: these calls now hold the library lifecycle lock and return `ErrNotInitialized` when the library is not loaded. After `ShutdownPlugins` the native libraries stay loaded until the process exits, so destroy every framework object first.

`PostStartApp` / `PostStopApp` now reject targets containing embedded NUL instead of letting native C string handling run a prefix. `BindTarget` does not work with the bundled Windows IPC Provider: that Provider controls the whole child desktop and does not rebind per window.

The HarmonyOS controller needs a locally installed HDC; an empty serial only auto-selects when `hdc list targets` returns exactly one device, and independent touch down/move/up and key down/up are unsupported. IPC connection descriptors carry credentials, and construction does not validate the token — the handshake happens in `PostConnect`.

## 7. Verify the migration

- [ ] Use one current MaaFramework release for all four libraries, and confirm `Init` no longer returns `SymbolLookupError`.
- [ ] Change ID variables in event handling to `int64`, including struct fields, map keys, and function signatures.
- [ ] Handle success, cancellation, and failure separately on stop paths instead of using `Failure()` to detect a stop.
- [ ] Recheck logic that depends on `Done()`, `Status.String()`, and terminal task event names.
- [ ] Review encoded OCR thresholds and the new Pipeline fields.
- [ ] Run `go build ./...`, `go vet ./...`, and the relevant tests.
