# Luma 1.1.0-beta.29

[English](#english) · [使用与构建指南](GUIDE.md) · [开源许可](OPEN_SOURCE.md) · [贡献指南](CONTRIBUTING.md) · [安全反馈](SECURITY.md)

Luma 是基于 [mihomo](https://github.com/MetaCubeX/mihomo/tree/v1.19.35) 的跨平台代理客户端，支持简体中文和英文。

**Beta 29 为源码预览版。** [构建状态](https://github.com/changfengoss/clash-luma/actions/workflows/build.yml) · [构建与发布流程](RELEASE.md)

本次没有发布安装包。请自行提供有权使用的节点或订阅。内置示例仅包含直连和拒绝规则，不能提供远程代理。

| 平台 | 支持的功能 | 开发入口 |
| --- | --- | --- |
| Windows、macOS | 系统代理、TUN、托盘与快速切换 | [桌面构建](GUIDE.md#从源码构建) |
| Linux x64 | GNOME / KDE 系统代理、桌面托盘 | [Linux 构建与打包](GUIDE.md#从源码构建) |
| Android | VPN 服务、应用分流、扫码导入 | [Android](GUIDE.md#android) |
| iOS | Network Extension、扫码导入、小组件 | [iOS 自签与真机验证](IOS.md) |

### 从源码开始

准备 Git 和 Go 1.26 或兼容的更新版本。在仓库根目录构建当前桌面平台的开发版本。

```sh
git clone https://github.com/changfengoss/clash-luma.git
cd clash-luma
go mod verify
go test ./...
go build -o build/luma ./cmd/luma
./build/luma
```

Windows 使用 `go build -o build/luma.exe ./cmd/luma`，然后运行 `.\build\luma.exe`。移动端需额外的 SDK 和工具链。iOS 系统 VPN 还需要对应的开发者签名及权限。完整操作见 [GUIDE.md](GUIDE.md)。

首次使用时，在「订阅」中导入链接、文件或二维码，选中配置后在「节点」页点闪电图标测试延迟。打开系统代理或 VPN 前，请检查当前模式、规则和默认出口。测速成功仅表示测试请求可达。

### Beta 29 的变更

- [GitHub Release 流程](RELEASE.md)支持 Windows x64、macOS 通用版、Linux x64 和 Android 社区版。iOS 保留完整网络扩展和小组件，请按[真机自签教程](IOS.md)自行编译。
- 桌面与 Android 社区版可手动检查新版，也可开启每天检查。默认关闭自动检查，下载和安装由你确认。客户端校验发布清单签名和文件摘要，Android 另核对安装包签名。
- [支持 Luma](SPONSORS.md) 完全自愿，暂未开通收款。客户端不集成支付或统计 SDK。

### English

Luma is a bilingual proxy client for Windows, macOS, Linux, Android and iOS. It supports subscription folders, QR imports, rule-based routing and batch latency checks. **Beta 29 is a source-only preview.** Bring your own authorized configuration. The included example only allows direct connections or rejects traffic.

Desktop and Android community builds offer optional daily update checks. Downloads and installation require user action. See [GitHub release packaging](RELEASE.md), [iOS device signing](IOS.md) and [voluntary support](SPONSORS.md). We do not accept payments.

[CI](https://github.com/changfengoss/clash-luma/actions/workflows/build.yml) checks five platforms. Publishing requires a separate manual workflow. Use the commands above with Git and Go 1.26 or newer to build the desktop client. On Windows, build with `go build -o build/luma.exe ./cmd/luma`. See the [build guide](GUIDE.md) for platform requirements and the [security policy](SECURITY.md) before reporting a problem.

Luma is distributed under [GNU GPL version 3](LICENSE). See the [modified mihomo sources](third_party/mihomo/LUMA.md) and [third-party notices](desktop/THIRD_PARTY_NOTICES.txt). Third-party components retain their respective licenses.
