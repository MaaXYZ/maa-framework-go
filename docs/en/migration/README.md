# v4.1.0 → v4.2.0 migration guide

English | [简体中文](../../zh/migration/README.md)

This guide covers the net changes from `v4.1.0` to `v4.2.0`. For earlier versions, see this directory at the corresponding Git tag.

Update the Go dependency:

```sh
go get github.com/MaaXYZ/maa-framework-go/v4@v4.2.0
```

## 1. Replace the MaaFramework shared libraries

v4.2.0 adds the Browser controller and HarmonyOS device discovery capabilities. `Init` now also requires their symbols in the MaaFramework and MaaToolkit libraries (`MaaBrowserControllerCreate`, `MaaToolkitBrowserPage*`, and `MaaToolkitHarmonyOSDevice*`). Replace all four libraries with one MaaFramework v6.1.0-rc.1 or newer release; libraries from v6.1.0-beta.2 or earlier make `Init` return `SymbolLookupError`, and replacing only the library named in the error keeps versions mixed.

These symbols are looked up on every host platform, even when a program does not use the browser or HarmonyOS features.

## 2. Update Go code (only when adopting the new APIs)

v4.2.0 has no breaking changes to existing public Go APIs, so current calls need no edits. The following entry points are optional additions:

| Capability | Entry points |
| --- | --- |
| Browser controller | `NewBrowserController`, `Connection`, `ConnectionMode`, and `InputMethod` in `controller/browser` |
| Browser page enumeration | `FindBrowserPages`, `BrowserPage` |
| HarmonyOS device discovery | `FindHarmonyOSDevices`, `HarmonyOSDevice` |

`FindBrowserPages` supports `Attach` and `Endpoint` only. `Launch` starts the browser on first connect, takes an empty target ID, and closes the browser it started on `Destroy`; `Attach` and `Endpoint` need a target ID returned by `FindBrowserPages`. Both `NewBrowserController` and `FindBrowserPages` reject invalid connection modes, invalid input methods (including `InputNone`), and string fields containing NUL before calling native code.

`FindHarmonyOSDevices` accepts a supplied HDC executable path or searches automatically when omitted, and returns an empty slice when the query succeeds with no online devices. HDC must be installed separately.

## 3. Verify the migration

- [ ] Use one MaaFramework v6.1.0-rc.1 or newer release for all four libraries, and confirm `Init` no longer returns `SymbolLookupError`.
- [ ] Review new entry-point calls if you use the browser or HarmonyOS device discovery APIs.
- [ ] Run `go build ./...`, `go vet ./...`, and the relevant tests.
