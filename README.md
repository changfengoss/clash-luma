# Luma 1.1.0-beta.28

[English](#english) · [使用与构建指南](GUIDE.md) · [开源许可](OPEN_SOURCE.md) · [贡献指南](CONTRIBUTING.md) · [安全反馈](SECURITY.md)

Luma 是基于 [mihomo](https://github.com/MetaCubeX/mihomo/tree/v1.19.35) 的跨平台代理客户端，支持简体中文和英文。

**Beta 28 为源码预览版。** [构建状态](https://github.com/changfengoss/clash-luma/actions/workflows/build.yml) · [构建与发布流程](RELEASE.md)

本次没有发布安装包。请自行提供有权使用的节点或订阅。内置示例仅包含直连和拒绝规则，不能提供远程代理。

| 平台 | 支持的功能 | 开发入口 |
| --- | --- | --- |
| Windows、macOS | 系统代理、TUN、托盘与快速切换 | [桌面构建](GUIDE.md#从源码构建) |
| Linux x64 | GNOME / KDE 系统代理、桌面托盘 | [Linux 构建与打包](GUIDE.md#从源码构建) |
| Android | VPN 服务、应用分流、扫码导入 | [Android](GUIDE.md#android) |
| iOS | Network Extension、扫码导入、小组件 | [iOS](GUIDE.md#ios) |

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

### Beta 28 的变更

- 推送和合并请求自动运行五个平台的编译、测试和开源检查。
- 桌面和 Android 可在手动构建时保留短期测试包，iOS 执行未签名设备验证。
- 增加发布演练、草稿检查和手动发布，校验提交、标签及对应源码。

### English

Luma is a bilingual proxy client for Windows, macOS, Linux, Android and iOS. It supports subscription folders, QR imports, rule-based routing and batch latency checks. **Beta 28 is a source-only preview.** Bring your own authorized configuration. The included example only allows direct connections or rejects traffic.

[CI](https://github.com/changfengoss/clash-luma/actions/workflows/build.yml) checks five platforms. Publishing requires a separate manual workflow. Use the commands above with Git and Go 1.26 or newer to build the desktop client. On Windows, build with `go build -o build/luma.exe ./cmd/luma`. See the [build guide](GUIDE.md) for platform requirements and the [security policy](SECURITY.md) before reporting a problem.

Luma is distributed under [GNU GPL version 3](LICENSE). See the [modified mihomo sources](third_party/mihomo/LUMA.md) and [third-party notices](desktop/THIRD_PARTY_NOTICES.txt). Third-party components retain their respective licenses.
