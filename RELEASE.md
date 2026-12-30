# Luma 发行操作指南

本轮从 1.1.0-beta.26（43）升级到 1.1.0-beta.27（44）。Beta 27 仅公开源码，不发布安装包或商店版本。内部包用于验证安装流程、升级兼容性和商店材料。平台签名、真机验收、公开分发分别进行。下列脚本不会上传商店或发布更新。macOS 公证命令会向 Apple 提交应用和磁盘映像，Windows 时间戳命令会联系时间戳服务。

## Beta 27 源码公开检查

1. 依照[开源说明](OPEN_SOURCE.md)复核新增依赖、版权声明、内核补丁和商店限制。检查 `git diff --cached --stat`，不要将测试截图、设备信息、真实订阅、证书或构建目录加入暂存区。
2. 运行 `python3 scripts/public_source.py --index`。在空目录检出本次暂存区后运行 `python3 scripts/audit_notices.py` 和 `python3 scripts/release.py check`，再对该目录运行独立的密钥扫描。提交前核对 `git write-tree` 与受测快照一致。
3. 核对将公开的提交、目标仓库和分支。只推送审核过的分支。以下打包及签名章节供以后单独验收时使用。

## Beta 26 内测检查

- 按 [Beta 26 验收](store/BETA.md#beta-26-验收) 核对实际出口。运行 `go test -count=1 -run 'TestDefaultExit|TestImportNames' ./internal/engine` 检查默认策略、全局模式和重名。
- 设置 `LUMA_WIDE_PHONE=1` 可在移动端页面测试中增加 952 × 426 的横屏用例。分别用 `LUMA_LIST_TEST=1`、`LUMA_STORE_TEST=1` 和 `LUMA_IMPORT_TEST=1` 检查节点操作、连接状态与导入预览。

- 检查订阅分组的升级、移动、组内导入、刷新、测速、备份与 WebDAV 同步。运行 `go test -race -count=1 -run '^TestFolder' ./internal/engine`，构建 `build/luma` 后按 [Beta 25 验收](store/BETA.md#beta-25-验收) 说明分别使用 Chromium 和 WebKit 运行 `node scripts/folders-test.cjs`。

- 导入回归运行 `go test -count=1 -run 'TestOutbound|TestImport' ./internal/engine`、`LUMA_IMPORT_TEST=1 node scripts/mobile-ui-test.cjs` 和 `node scripts/qr-test.cjs`。二维码测试使用本地回环地址及演示凭据。

- 运行 `python3 scripts/version.py` 和 `go vet ./...`。使用 `go build -o build/luma ./cmd/luma` 构建本地主程序后，运行 `node scripts/automation-test.cjs`。测试使用真实内核，模拟托盘传入的面板请求。
- 运行 `LUMA_PLATFORM_TEST=1 node scripts/mobile-ui-test.cjs` 检查两端从后台打开换线、旧面板关闭、授权和快捷入口。分别设置 `LUMA_TEST_OS=android` 和 `LUMA_TEST_OS=ios` 可单独执行。iOS 设定 `LUMA_WEBKIT_PATH` 后可使用 WebKit。
- 在 Mac 上运行 `bash scripts/test-widget.sh` 核对快照迁移、过期、时间回拨和状态字段。运行 `bash scripts/test-recovery.sh` 检查 Android 网络恢复和重试策略。

- 用本轮桌面程序执行 `LUMA_BIN=./build/luma node scripts/node-editor-test.cjs`。再运行 `LUMA_BETA20_TEST=1 node scripts/mobile-ui-test.cjs` 和 `LUMA_EDITOR_TEST=1 node scripts/mobile-ui-test.cjs`。前者使用模拟桥接测试表单和草稿，后者检查原文、定位和过期响应。

- 运行 `go test -count=1 ./...` 及 `go test -race -p=1 -count=1 -timeout=8m ./...`。在 macOS 或 Linux 上用 `go test -run 'Beta18|Beta19|Beta20|Beta24' -count=1 ./internal/engine` 单独复查导入预览、过期换线请求、商店策略及旧配置迁移。
- 运行 `LUMA_STORE_TEST=1 node scripts/mobile-ui-test.cjs`。此模式模拟两端从首次导入、授权重试到快速换线与检测失败恢复的操作。常规 Android 界面回归保留独立 APK 的兼容模式。
- 对照 `ios/Shared.swift`、Android 的 `Privacy.java` 和共享界面中的告知版本 3。验证从构建 41 升级后保留告知选择，首次使用时同意前不应自动连接或发起定时请求。用获授权的测试配置完成[真机验收](store/BETA.md#beta-24-验收)。

- 在 Mac 上运行 `bash scripts/ios-beta.sh --check`，确认主应用、Packet Tunnel 和 WidgetKit 均成功链接，场景入口与三个 PrivacyInfo.xcprivacy 均通过产物检查。签名、归档和导出也执行这组资源检查。以 Xcode 隐私报告复核最终二进制和所用 SDK。
- 运行 `node scripts/mobile-ui-test.cjs` 检查两端窄屏、常规竖屏和横屏的日期刻度与弹窗。用 `LUMA_QUICK_TEST=1` 和 `LUMA_POLL_TEST=1` 分别追加快捷入口与刷新测试。
- 使用 `scripts/package.py --installers --linux --deb` 生成含源码的桌面预览包。Debian 包在临时目录回读校验，内测校验和只用于验证文件完整性。发布者可用 `scripts/sign-release.py` 将同目录下的 Linux DEB 与 tar.gz 一并写入签名清单。当前内测未发布清单，桌面自动检查默认关闭。
- `scripts/android.sh --beta-apk` 检查 API 26 到 36 的签名与原生库对齐。比较上一版证书与版本号，保留测试签名密钥。商店版本仍按独立流程签名，不要上传测试 APK。
- iOS 设备、归档和导出均检查签名使用的证书是否在对应描述文件中、是否由同一身份签署三个目标，以及能力和到期时间。TestFlight 额外拒绝开发、临时和企业描述文件。没有合适的 Apple 证书时仅交付源码。
- 运行 `bash scripts/test-linux.sh` 、`bash scripts/test-linux-units.sh`、`node scripts/large-profile-test.cjs` 和 [平台验收](store/BETA.md)。虚拟显示、模拟接口及加速回放的结果应与设备报告分开记录。

## 1. 确认版本和分发身份

**App Store 和 Google Play 均不上架中国大陆（CN）。** 首次上架或调整地区时，按[商店发行地区清单](store/REVIEW.md#商店发行地区)分别复核两个商店后台的设置。

1. 在可信源码目录运行命令。版本数据见 [release.json](release.json)。升级须同时递增版本号和构建号，保留前一批的版本号、三个 APK 和可信的 SHA256SUMS.txt。使用上一轮同一份测试签名库 `build/debug.jks`。新生成的测试证书无法覆盖旧应用。请勿将密钥放进源码归档或发布目录。
2. 确认应用 ID、发行主体、支持联系方式、隐私政策、许可与分发地区。按 [商店审核准备清单](store/REVIEW.md) 逐项复核。正式生成网页时一起设置 `LUMA_PUBLISHER`、`LUMA_CONTACT`、`LUMA_EFFECTIVE`，在后续每一台核对机器上保持相同值。设置 `LUMA_PACKAGE_ID` 为已注册的 Play 应用 ID。改变发行信息后重新构建。
3. 仅在更新版本或网页信息时执行 `python3 scripts/version.py --write`。Windows 资源变化需要 rsrc。随后用 `python3 scripts/version.py` 检查各平台、界面和网页一致性。归档后不要修改源码或换行符。

## 2. 构建内部验收包

在 [构建说明](GUIDE.md#从源码构建) 的工具基础上，准备 Go 1.26、C 编译器、Python 3.11+、OpenSSL 3、Node.js、Playwright、Chromium、Bash、JDK 21、Android SDK 36、Build Tools 36.0.0、NDK 27.3.13750724 和 bundletool。设置 ANDROID_HOME、JAVA_HOME、BUNDLETOOL、CHROME、LIPO。确保 makensis 可用。Linux 制作镜像还需要 mkfs.hfsplus、fsck.hfsplus 和 libdmg-hfsplus 的 hfsplus 与 dmg。

```sh
STAGE=../dist/1.0.0-preflight
PREVIOUS=../dist/1.0.0-rc.3
SIGNED=build/approvals
python3 scripts/release.py build "$STAGE" --previous "$PREVIOUS"
python3 scripts/release.py verify "$STAGE"
```

- `build` 运行元数据检查、Go 竞态检测和静态检查、Java 策略测试、分发和界面回归，随后生成桌面程序、Android 各变体和商店截图。请在构建前取消设置 MOBILE_AAR。上版校验清单须来自可信来源，可另用 `LUMA_TEST_SHA256` 固定测试证书指纹。
- 仅跑检查可用 `python3 scripts/release.py check`。已经在同一份源码上独立完成检查、编译和截图时，使用 `python3 scripts/release.py package "$STAGE" --previous "$PREVIOUS"`。它复用本地构建，无法证明所有二进制都由当前源码编译。交付前优先使用干净环境重建。
- 选择不存在的输出目录。写出前核对 10 个归档和安装包、源码、界面、更新公钥、Android 升级身份及商店材料。`READINESS.json` 仅记录初始状态，未列入 `SHA256SUMS.txt`。验收目录禁止放置 `latest.json`。
- 桌面用户先备份并从托盘退出。客户端只向正式版用户推荐更高的正式版。RC3 可升级到 1.0.0。同版本内部包换为签名包时需手动覆盖安装。Android 先验证加密备份并移到应用外，正式签名与测试签名不同时无法直接覆盖。详见 [真机测试指南](store/BETA.md)。

## 3. 分平台签名

分别在可信的原生构建机上保留同批源码、完整验收目录、原始构建产物及环境配置。每次指定同一个批次的签名结果根目录。使用独立的签名环境提供凭据，避免将私钥、密码和真实订阅写进命令记录。每个平台结果子目录应由脚本新建。

| 平台 | 工具与身份 | 签名操作 |
| --- | --- | --- |
| Windows | Windows SDK、NSIS、已安装的代码签名证书。LUMA_CERT 为 40 位十六进制证书指纹，LUMA_TSA 为 HTTPS 时间戳地址 | `python scripts/release.py sign ../dist/1.0.0-preflight windows --signed build/approvals --timestamp-url "$env:LUMA_TSA"`（PowerShell） |
| macOS | Developer ID Application 证书指纹 LUMA_CERT 和已有的钥匙串公证配置 LUMA_NOTARY_PROFILE。仅在获准提交 Apple 公证后运行 | `python3 scripts/release.py sign "$STAGE" macos --signed "$SIGNED" --notarize "$LUMA_NOTARY_PROFILE"` |
| Android | Bash 4+、JDK、BUNDLETOOL、LUMA_PACKAGE_ID、项目外的 LUMA_KEYSTORE、LUMA_KEY_ALIAS、LUMA_STORE_PASS、LUMA_KEY_PASS 和已独立核对的 LUMA_UPLOAD_SHA256 | `python3 scripts/release.py sign "$STAGE" android --signed "$SIGNED"` |
| iOS | macOS、Xcode、XcodeGen、LUMA_ID 和 LUMA_TEAM_ID。为主应用和 .tunnel 扩展配置分发证书、描述文件、Network Extension、App Group 与钥匙串共享，另为 .widget 目标配置签名和同一 App Group | `python3 scripts/release.py sign "$STAGE" ios --signed "$SIGNED"` |

桌面签名输入为 `build/desktop/windows/Luma.exe` 或 `build/desktop/macos/Luma.app`，须与验收包一致。原生脚本还在验收目录下创建 signed-windows 或 signed-darwin。Android 需要同批 `build/Luma-Android-play-unsigned.aab`。iOS 由 Xcode 生成并校验本地 IPA。上传商店及开启测试轨道均须另行操作。

## 4. 记录实际验收结果

将分平台输出聚合到 `$SIGNED/windows`、`$SIGNED/macos`、`$SIGNED/android` 和 `$SIGNED/ios`。保留安装包及 `signing.json`，只在完成测试后填写对应目录的 `acceptance.json`。记录设备和系统 `deviceOS`、实际连续运行小时数 `continuousHours`，按 [测试指南](store/BETA.md) 对已通过的项目逐个填 true。每个平台至少连续运行 8 小时并复核耗电。禁止用回放次数代替真实时长。保留脱敏的安装、切网、睡眠唤醒、恢复和卸载记录。移动端另需商店内部测试、真实截图和披露核对。

```sh
python3 scripts/release.py status "$STAGE" --signed "$SIGNED"
```

退出码 0 表示四个平台记录齐全，2 表示仍有待办，1 表示校验失败。签名记录关联了版本、源码和文件摘要。记录用于团队追溯，任何有写权限的人都可以改写。验收人仍应使用原生工具独立核实发布者和公证状态。文件变动后重新签名并验收。

## 5. 组装桌面更新与撤回

仅当两个桌面平台均已签名、验收完毕且允许签发更新清单时，在隔离环境配置 `LUMA_SIGNING_KEY` 指向项目、验收和输出目录之外的匹配 Ed25519 私钥。移动端可以独立安排测试和上架。

```sh
python3 scripts/release.py assemble "$STAGE" --signed "$SIGNED" --out build/desktop-public
python3 scripts/release.py verify-feed build/desktop-public
```

输出只有两份原生安装包、两个桌面 ZIP、对应源码、签名清单和校验文件。核对最终托管路径与客户端指定的 HTTPS 更新源，先验证文件可下载，再单独批准启用清单。出现严重异常时暂停推送和商店分发，保留问题包摘要及脱敏复现记录。先关闭系统代理与 TUN 并核对网络恢复。不要强制降级已迁移的配置库。发布修复时使用更高版本并重走上述流程。
