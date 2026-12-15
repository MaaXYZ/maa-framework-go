<!-- markdownlint-disable MD033 MD041 -->
<p align="center">
  <img alt="LOGO" src="https://cdn.jsdelivr.net/gh/MaaAssistantArknights/design@main/logo/maa-logo_512x512.png" width="256" height="256" />
</p>

<h1 align="center">MaaFramework Go 绑定</h1>

<div align="center">
  <div>
    <a href="https://github.com/MaaXYZ/maa-framework-go/blob/main/LICENSE.md"><img alt="license" src="https://img.shields.io/github/license/MaaXYZ/maa-framework-go"></a>
    <a href="https://pkg.go.dev/github.com/MaaXYZ/maa-framework-go/v4"><img alt="go reference" src="https://pkg.go.dev/badge/github.com/MaaXYZ/maa-framework-go/v4.svg"></a>
  </div>
  <div>
    <a href="https://github.com/MaaXYZ/MaaFramework/releases/tag/v6.1.0-rc.1"><img alt="MaaFramework" src="docs/static/maafw-badge.svg"></a>
    <a href="https://deepwiki.com/MaaXYZ/maa-framework-go"><img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki"></a>
  </div>
</div>

<br />

<p align="center">
  <a href="README.md">English</a> | 简体中文
</p>

[MaaFramework](https://github.com/MaaXYZ/MaaFramework) 的 Go 语言绑定。MaaFramework 是一个基于图像识别的跨平台自动化测试框架。本绑定基于 [purego](https://github.com/ebitengine/purego) 实现，桌面平台无需 Cgo；Android 构建是例外，详见 [Android 构建指南](docs/zh/guides/android.md)。

## 要求

- **Go 1.25 及以上**
- **MaaFramework v6.1.0-rc.1 或更新版本** - 请使用同一发行版的四个运行时库。即使应用只用 ADB，`maa.Init` 也会在启动时解析 Browser 和 HDC 设备枚举所需的符号。本绑定跟踪最新的 MaaFramework 版本（包括预发布版）。头部徽章记录的是本绑定发布前通过单元测试的 MaaFramework 版本。

## 安装

### 1. 安装 Go 包

```shell
go get github.com/MaaXYZ/maa-framework-go/v4
```

### 2. 下载 MaaFramework

根据你的平台下载 [MaaFramework Release](https://github.com/MaaXYZ/MaaFramework/releases) 并解压。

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

- [常见问题](docs/zh/guides/faq.md)
- [运行时库加载](docs/zh/guides/library-loading.md)
- [Android 构建指南](docs/zh/guides/android.md)
- [iOS 设备发现与控制](docs/zh/guides/ios.md)
- [HarmonyOS HDC 与 IPC 控制器](docs/zh/guides/harmonyos-and-ipc.md)
- [MaaFramework 快速开始](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/1.1-%E5%BF%AB%E9%80%9F%E5%BC%80%E5%A7%8B.md)
- [任务流水线协议](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/3.1-%E4%BB%BB%E5%8A%A1%E6%B5%81%E6%B0%B4%E7%BA%BF%E5%8D%8F%E8%AE%AE.md)
- [集成文档](https://github.com/MaaXYZ/MaaFramework/blob/main/docs/zh_cn/2.1-%E9%9B%86%E6%88%90%E6%96%87%E6%A1%A3.md)
- [Go 包文档](https://pkg.go.dev/github.com/MaaXYZ/maa-framework-go/v4)
- [迁移指南](docs/zh/migration/README.md)

通过 `FindHarmonyOSDevices` 选择 HDC 路径和设备序列号。连接 Chrome 时，先用 `FindBrowserPages` 选择页面，再将同一份 `browser.Connection` 和目标 ID 传给 `NewBrowserController`。Launch 模式传空目标 ID，连接时打开指定网址。

## 贡献

欢迎提交问题报告、功能建议和 Pull Request。开发环境、检查命令和 Pull Request 要求见[贡献指南](docs/zh/contributing.md)。

## 许可证

本项目采用 [LGPL-3.0 许可证](LICENSE.md)。

## 社区

- **QQ 群**: 595990173
- **GitHub Discussions**: [MaaFramework Discussions](https://github.com/MaaXYZ/MaaFramework/discussions)
