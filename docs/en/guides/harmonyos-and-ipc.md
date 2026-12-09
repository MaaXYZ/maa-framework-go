# HarmonyOS HDC and IPC controllers

English | [简体中文](../../zh/guides/harmonyos-and-ipc.md)

Use an SDK from MaaFramework `v6.1.0-beta.1` or a newer compatible release. Keep the native libraries and backend libraries from the same SDK. The new entry points must resolve during `maa.Init` even when the selected platform or build does not support one of the backends. A missing symbol produces `SymbolLookupError`.

## HarmonyOS devices

Install HDC on your desktop host and supply its executable path. MaaFramework does not bundle HDC. An empty serial selects a target only when `hdc list targets` returns exactly one device.

```go
ctrl, err := maa.NewHarmonyOSControllerWithOptions(hdcPath, serial)
```

The default capture setting tries `snapshot_display` and falls back to `screenCap`. To select a specific method, pass an option such as `maa.WithHarmonyOSScreencapMethod(harmonyos.ScreencapScreenCap)`. Import `github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos` for the method flags.

The full `NewHarmonyOSController` constructor also accepts `config` and `agentPath`. `config` must be a JSON object, with `""` treated as `"{}"`. Both arguments are reserved and do not configure command templates or launch a device-side agent. Independent touch down/move/up and key down/up are unsupported. See the [native HDC methods](https://github.com/MaaXYZ/MaaFramework/blob/v6.1.0-beta.1/docs/en_us/2.4-ControlMethods.md#harmonyos).

## IPC Providers and Windows child desktops

For a listening Provider, pass its credential-bearing JSON descriptor to `maa.NewIPCController`. The native backend requires a `tcp://127.0.0.1:<port>` endpoint and a nonempty token. Keep the descriptor out of logs and saved settings. Creating a controller does not validate the token with the Provider. The handshake takes place in `PostConnect`.

On Windows, `maa.StartWin32ChildSessionProvider()` starts the SDK's bundled `MaaControllerProvider.exe` in the user's RDP child desktop and returns `(session, descriptor, err)`. Call it off the UI thread because Windows may prompt for authorization or sign-in. Pass the descriptor directly to `maa.NewIPCController`. Keep the session alive while using the controller. Destroy the tasker before the controller, then destroy the session to stop its Provider and disconnect the child desktop. Applications open in the child desktop remain running. See the [native IPC contract](https://github.com/MaaXYZ/MaaFramework/blob/v6.1.0-beta.1/docs/en_us/rfcs/IpcController.md).

Both constructors return owned, unconnected controllers. Call `PostConnect`, check its error, and wait for a successful job before binding to a tasker.
