<!-- markdownlint-disable MD033 MD041 -->
<p align="center">
  <img alt="LOGO" src="https://cdn.jsdelivr.net/gh/MaaAssistantArknights/design@main/logo/maa-logo_512x512.png" width="256" height="256" />
</p>

<h1 align="center">MaaFramework Go 绑定</h1>

<div align="center">
  <div>
    <a href="https://github.com/MaaXYZ/maa-framework-go/blob/main/LICENSE.md">
      <img alt="license" src="https://img.shields.io/github/license/MaaXYZ/maa-framework-go">
    </a>
    <a href="https://pkg.go.dev/github.com/MaaXYZ/maa-framework-go/v4">
      <img alt="go reference" src="https://pkg.go.dev/badge/github.com/MaaXYZ/maa-framework-go/v4.svg">
    </a>
    <a href="https://goreportcard.com/report/github.com/MaaXYZ/maa-framework-go/v4">
      <img alt="go report" src="https://goreportcard.com/badge/github.com/MaaXYZ/maa-framework-go/v4">
    </a>
  </div>
  <div>
    <a href="https://github.com/MaaXYZ/MaaFramework/releases/tag/v5.14.3">
      <img alt="maa framework" src="https://img.shields.io/badge/MaaFramework-v5.14.3-blue">
    </a>
    <a href="https://deepwiki.com/MaaXYZ/maa-framework-go">
      <img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki">
    </a>
  </div>
</div>

<br />

<p align="center">
  <a href="README.md">English</a> | 简体中文
</p>

[MaaFramework](https://github.com/MaaXYZ/MaaFramework) 的 Go 语言绑定。MaaFramework 是一个基于图像识别的跨平台自动化测试框架。

> **无需 Cgo！** 基于 [purego](https://github.com/ebitengine/purego) 的纯 Go 实现。Android 构建是例外，详见 [Android 构建指南](docs/zh/guides/android.md)。

## 特性

- **跨平台控制器** - ADB、HarmonyOS（HDC）、iOS、Win32、Linux、macOS、PlayCover、Android Native 与 IPC
- **录制与回放** - 将控制器操作记录为 JSONL，并用于调试与回归测试
- **虚拟手柄控制器**（仅 Windows）- 通过 ViGEm 实现手柄自动化
- **Toolkit 工具能力** - 发现 ADB、iOS 设备和桌面窗口，管理 macOS 自动化权限
- **图像识别** - 模板匹配、OCR、特征检测
- **自定义扩展** - 以纯 Go 编写自定义识别、动作和控制器
- **Agent 支持** - 从外部进程执行自定义识别与动作逻辑
- **异步任务与事件** - 轮询 Job 状态与任务详情，或订阅 Resource、Controller、Tasker 事件
- **Pipeline v2 模型 API** - 类型化构造器生成嵌套 v2 JSON

## 要求

- **Go 1.25 及以上**
- **MaaFramework** - 本绑定跟踪最新的 MaaFramework 版本（包括预发布版），不保证兼容更早的版本。头部徽章记录的是本绑定发布前通过单元测试的 MaaFramework 版本，是验证基线，不是版本要求。

开发分支需要完整的 MaaFramework SDK，最低为 `v6.1.0-beta.1`，包括 `MaaControlUnit` 和使用的后端。所有平台的 `Init` 均要求新的 HarmonyOS、IPC 和 Windows 子会话符号。AgentClient 和 AgentServer 需一并升级到协议 v9。外部停止后，可通过 `job.Cancelled()` 判断运行中和排队的任务是否已取消。任务终态回调仍可能使用旧事件名，请读取 `TaskerTaskDetail.Status` 获取实际状态。

对于直接在 macOS 上运行、不经过 PlayCover 的原生 iOS 应用，可在 MaaFramework `v6.1.0-beta.2` 或更新版本上将 `macos.InputGesture` 传给 `NewMacOSController`。此实验模式支持后台手势，仅接受触点 0，需要辅助功能权限，不支持滚动或仅悬停的移动。参见[原生手势模式说明](https://github.com/MaaXYZ/MaaFramework/blob/v6.1.0-beta.2/docs/zh_cn/2.4-控制方式说明.md#macos-input)。

## 安装

### 1. 安装 Go 包

```shell
go get github.com/MaaXYZ/maa-framework-go/v4
```

### 2. 下载 MaaFramework

根据你的平台下载 [MaaFramework Release](https://github.com/MaaXYZ/MaaFramework/releases) 并解压。

| 平台 | 架构 | 下载 |
|------|------|------|
| Windows  | amd64       | `MAA-win-x86_64-*.zip` |
| Windows  | arm64       | `MAA-win-aarch64-*.zip` |
| Linux    | amd64       | `MAA-linux-x86_64-*.zip` |
| Linux    | arm64       | `MAA-linux-aarch64-*.zip` |
| macOS    | amd64       | `MAA-macos-x86_64-*.zip` |
| macOS    | arm64       | `MAA-macos-aarch64-*.zip` |
| Android  | amd64       | `MAA-android-x86_64-*.zip` |
| Android  | arm64       | `MAA-android-aarch64-*.zip` |

### 3. 加载运行时库

使用 maa-framework-go 构建的程序需要 MaaFramework 动态库才能运行。这里列出两种常用的加载方式；环境变量、系统库目录等其他方式及库文件清单见[运行时库加载指南](docs/zh/guides/library-loading.md)。

1. **库目录** - 通过 `WithLibDir` 指定包含库文件的目录：

   ```go
   if err := maa.Init(maa.WithLibDir("path/to/MaaFramework/bin")); err != nil {
       return err
   }
   ```

2. **工作目录** - 将库及其依赖放入程序的工作目录，并显式选择该目录：

   ```go
   if err := maa.Init(maa.WithLibDir(".")); err != nil {
       return err
   }
   ```

## 快速开始

以下片段展示核心步骤。运行时初始化、设备发现、对象创建和退出清理见[完整快速开始示例](examples/quick-start/main.go)。运行前设置 `NewAdbController` 的 agent 二进制目录，并在 `examples/quick-start` 下运行，使 `./resource` 指向示例自带的资源包。

```go
// Initialize MAA, find an ADB device, and create ctrl (see the full example).
connectJob, err := ctrl.PostConnect()
if err != nil {
	return fmt.Errorf("post connect: %w", err)
}
if !connectJob.Wait().Success() {
	return errors.New("ADB controller connection failed")
}

// Create res before loading the resource bundle.
bundleJob, err := res.PostBundle("./resource")
if err != nil {
	return fmt.Errorf("post resource bundle: %w", err)
}
if !bundleJob.Wait().Success() {
	return errors.New("resource bundle loading failed")
}

// Create tasker after the controller is connected and the resource is loaded.
if err := tasker.BindController(ctrl); err != nil {
	return fmt.Errorf("bind controller: %w", err)
}
if err := tasker.BindResource(res); err != nil {
	return fmt.Errorf("bind resource: %w", err)
}
if !tasker.Initialized() {
	return errors.New("tasker initialization check failed")
}

taskJob, err := tasker.PostTask("Startup")
if err != nil {
	return fmt.Errorf("post task: %w", err)
}
if !taskJob.Wait().Success() {
	return errors.New("Startup task failed")
}
detail, err := taskJob.GetDetail()
if err != nil {
	return fmt.Errorf("get task detail: %w", err)
}
fmt.Println(detail)
```

## 示例

更多示例请查看 [examples](examples) 目录：

- [quick-start](examples/quick-start) - 基础使用
- [custom-action](examples/custom-action) - 自定义动作
- [custom-recognition](examples/custom-recognition) - 自定义识别
- [agent-client](examples/agent-client) - Agent 客户端
- [agent-server](examples/agent-server) - Agent 服务端

## 文档

- [运行时库加载](docs/zh/guides/library-loading.md)
- [Android 构建指南](docs/zh/guides/android.md)
- [iOS 设备发现与控制](docs/zh/guides/ios.md)
- [HarmonyOS HDC 与 IPC 控制器](docs/zh/guides/harmonyos-and-ipc.md)
- [常见问题](docs/zh/guides/faq.md)
- 迁移指南：[v3 → v4](docs/zh/migration/from-v3.md)、[beta.18 → beta.19](docs/zh/migration/from-v4.0.0-beta.18.md)、[beta.19 → v4](docs/zh/migration/from-v4.0.0-beta.19.md)。
- [变更记录](CHANGELOG.md)
- [MaaFramework 快速开始](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/1.1-%E5%BF%AB%E9%80%9F%E5%BC%80%E5%A7%8B.md)
- [任务流水线协议](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/3.1-%E4%BB%BB%E5%8A%A1%E6%B5%81%E6%B0%B4%E7%BA%BF%E5%8D%8F%E8%AE%AE.md)
- [集成文档](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/2.1-%E9%9B%86%E6%88%90%E6%96%87%E6%A1%A3.md)
- [Go 包文档](https://pkg.go.dev/github.com/MaaXYZ/maa-framework-go/v4)

## 贡献

欢迎提交问题报告、功能建议和 Pull Request。开发环境、检查命令和 Pull Request 要求见[贡献指南](docs/zh/contributing.md)。

## 许可证

本项目采用 [LGPL-3.0 许可证](LICENSE.md)。

## 社区

- **QQ 群**: 595990173
- **GitHub Discussions**: [MaaFramework Discussions](https://github.com/MaaXYZ/MaaFramework/discussions)
