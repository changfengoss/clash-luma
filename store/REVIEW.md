# Luma 1.1.0-beta.28 · 商店审核准备清单

扫码为可选功能。核对 Android CAMERA 权限和可选相机硬件声明、iOS 主应用 NSCameraUsageDescription 及隐私文案。相机仅用于用户发起的设备端识别，不上传画面。不授权仍可选择图片或粘贴链接。请在真机检查系统权限弹窗和退出后的相机释放。

**状态为内部预览。** 尚未提交审核，未配置正式开发者身份、域名、商店签名或可供审核员使用的节点。本清单是工程自查，不能证明政策、法律或许可合规。提交前请按当时有效的官方规则和适用地区要求再核对。

## 商店发行地区

**App Store 和 Google Play 均不上架中国大陆（CN）。** 首次发布及以后调整地区时，逐项核对目标市场，避免直接勾选所有地区。香港、澳门、台湾的发行决定分别确认。此项仅适用于两家商店，保留简体中文界面。

- [ ] 在 App Store Connect 复核已保存的上架地区，确认不包含中国大陆。
- [ ] 在 Google Play Console 复核正式版的发行地区，确认不包含中国大陆。如配置了单独面向公众的测试地区，也一并复核。

## 先处理会影响发行的事项

| 事项 | 交付物及验收标准 |
| --- | --- |
| 主体和地区 | Apple VPN 应用通过组织开发者账号提交。核对 Google Play 对 VPN 应用的组织账号及验证要求，准备主体资料、D‑U‑N‑S（如适用）、有效支持渠道和联系人。逐一核实拟发行地区的 VPN 许可及加密进出口义务。 |
| 开源许可 | Luma 与内置 mihomo 采用 GPLv3。为每个二进制版本保留对应源码、补丁、许可证、依赖与构建说明，安排合规的公开获取方式。逐项核对商店使用条款、数字版权管理、签名及设备安装限制和 GPLv3 第 6、10 条的关系，尤其是 App Store。请取得专业结论，必要时向权利人获得额外授权或更换相关组件。仅附源码无法自动解决发行条款冲突。 |
| 隐私与服务 | 核对 [隐私政策](privacy-zh.html) 和 [使用条款](terms-zh.html)，补齐身份、联系方式、生效日和保留期限。校对应用内文本并更新告知版本号。以无需登录、可公开访问的 HTTPS 地址托管中英文页面及支持页，填报 Play 数据安全表和 Apple 隐私标签。无广告 SDK 不等于可直接申报“未收集”。 |
| 传输 | 商店版在授权前和隧道启动时检查节点、首条 MATCH 和 GLOBAL，内核阻止 DIRECT、COMPATIBLE 及直连回退。校验不探测远端可用性。请用授权测试节点核验 TCP、UDP、IPv6、DNS、节点失效、排除应用、隧道断开及第三方资源访问。分别记录系统连接与实际出口。校验通过不代表所有流量均经加密节点。 |
| 审核访问 | 准备限时、限额、无个人信息的测试配置，在审核期保持有效。通过商店的私密审核说明传递。不要在源码、截图或公开文案中放入密钥、订阅链接和真实访问记录。 |

## Google Play

1. 锁定最终应用 ID 和递增版本号。Android 最低 API 26，目标与编译 API 36。构建选项 `--bundle` 开启严格节点校验。两个 debug APK 与独立的 beta-test APK 均使用兼容策略。请用已签名的正式候选 AAB 走内部测试轨道，核实商店版节点限制。
2. 使用单独的上传密钥，核对证书指纹和 Play App Signing 设置。测试 APK 与正式商店签名通常不同，迁移前先导出并验证备份。确认拆分安装、升级、16 KB 内存页设备、32 位兼容性、系统栏和软键盘遮挡。
3. 在详情页如实披露 VpnService。完成 VPN 服务声明及前台服务相关申报，逐项说明 `systemExempted` 的 VPN 用途，核对最近 Android 版本在前台启动和系统恢复场景中的条件。核查通知权限拒绝、快捷磁贴、始终开启、无 VPN 时阻断、设备重启、锁屏和应用被终止。
4. 录制一段连续真机视频，演示首次告知、拒绝和重新同意、导入测试配置、系统授权、连接、切换应用与节点、通知、断开及撤回。按 Play Console 当时的声明要求选择时长和提供可访问的私密链接。
5. 应用通过 launcher 查询列出可选应用，未申请 QUERY_ALL_PACKAGES。确认名单不外传。核查用户选择的服务、后台订阅和规则更新、DNS、测试端点及日志用途。若增加统计或崩溃报告，先更新披露和授权流程。

## App Store

Beta 17 在主应用和 Packet Tunnel 中为运行计时声明 `35F9.1`，为应用及共享容器文件元数据声明 `C617.1`。主应用还为用户通过文档选择器授权的文件声明 `3B52.1`。小组件不链接 Go 内核。修改依赖或数据用途后重新核对 [Apple API 用途说明](https://developer.apple.com/documentation/bundleresources/app-privacy-configuration/nsprivacyaccessedapitypes/nsprivacyaccessedapitype)、归档隐私报告和商店数据披露。

1. 设置唯一的 `LUMA_ID`。主应用、`.tunnel` 和 `.widget` 扩展必须使用同一团队和 App Group。核对三个签名描述文件。仅主应用及隧道扩展使用共享钥匙串组和 Packet Tunnel 权限。检查实际产物中的 `LumaGroup`、`LumaKeyGroup` 与 entitlements 一致。用 Xcode 真机构建，检查归档验证、SDK 要求、隐私清单与加密出口问卷。
2. 当前使用 NETunnelProviderManager、NEPacketTunnelProvider 和公开的 packetFlow 接口。扩展为 IPv4、IPv6 设置默认路由，将 DNS 指向隧道内虚拟地址，并由设备上的 mihomo 栈分流。对照 TN3120 复核本地处理、DNS、直接出口和远端隧道的实际用途。仅使用 Network Extension API 无法证明满足审核要求。若被认定为不适用的本地代理用途，先调整架构，再提交。
3. 首次使用时先告知数据去向，用户主动同意后才初始化内核，系统 VPN 授权另行申请。按审核指南 5.4 审查实际数据处理和对第三方的传递，确认无广告、出售、追踪或无关用途。核查连接时拒绝撤回、断开后可撤回、撤回后系统设置启动也受限。
4. 用真机验证单配置迁移、多配置切换、首次解锁前后的 Keychain 访问、设备切换和卸载重装、扩展内存峰值、Wi‑Fi 与蜂窝切换、网络中断和系统 VPN 设置。完成 TestFlight 测试后，替换所有模拟截图，包括需要的 iPad 尺寸。

## 正式版验收记录

使用签名流程生成的 `signing.json` 和 `acceptance.json` 区分各平台及不同构建。合并记录时确认来源可信，并独立核实真实签名、审核材料、运营主体、商店账户和发布地区。每次更换签名包后重新核对。内部验收包、模拟截图、测试证书及未填写的政策页面不能直接提交商店。

## RC3 追加核查

- Android 以真实设备验证网络身份不变时的 IP 续租、DNS 列表调整、锁屏唤醒与 VPN 权限撤销。核对地址和 DNS 内容未包含在诊断摘要或反馈材料中。
- 安装正式候选包后按[测试指南](BETA.md)记录版本、系统版本、环境、步骤、结果及未通过项目。iOS 必须分别核对主应用和 Packet Tunnel 扩展的授权和实际签名。保留 Play 内部测试与 TestFlight 的真实记录。
- 随包预览图和隐私政策仍是草稿。发布前需替换真机截图、补齐实际运营主体、支持联系方式与政策地址，核对发布地准入、许可证、VPN 用途和数据披露。

## RC2 追加核查

- 用实际签名的分发包验证省电模式改变、前后台切换、频率偏好持久化、VPN 持续连接和撤销授权。刷新频率保留在设备上。Android 电量采样仅在外部测试脚本显式选择时执行。
- 使用相同设备、相同屏幕亮度、相近流量与网络条件进行对照测试。前台查询次数下降不能直接写成续航提升。审核截图和商店描述中不要声称已验证真机耗电或长时间可靠性。
- 对照[测试指南](BETA.md)记录实际持续时间。将加速回放、模拟结果、真实设备和分发渠道的结果分开保存。

## RC1 追加核查

- 在测试设备上对照[测试指南](BETA.md)记录进程变化与内存、锁屏时长和耗电，核对复制摘要的字段。诊断计数不持久化，无自动上传。
- Play 上传前，用 `bash scripts/sign-android.sh --play` 核对包名和上传证书指纹，检查候选 AAB 与实际内部轨道安装的包名和版本。上传证书与 Play 应用签名证书分别留档。
- TestFlight 候选包使用 `bash scripts/ios-beta.sh --testflight` 在 Mac 上本地导出，检查主程序及扩展均使用有效分发描述文件。仍需在 Apple 工具中验证、提交并用 TestFlight 实际安装。
- 核实真机结果后再决定发行。桌面升级、Android 真机和 iOS 签名分开记录，不能用模拟器或本地元数据验证代替。

## Beta 3 追加核查

- 检查升级时加密配置迁移、旧文件保留、名称和筛选结果、未保存草稿提示及当前配置不可直接删除。
- Android 在非计费、计费及未知费用网络间切换，验证仅限制自动下载。记录厂商省电策略与后台唤醒，不根据模拟结果推断真机续航。
- iOS 在主应用与系统设置分别发起连接，验证扩展启动时采用最新选择，断开后可读回收藏及模式。测试订阅更新中途启动 VPN、同时写入失败、App Group 缺失和钥匙串锁定。

## Beta 2 回归核查

- 确认本机诊断不额外发起联网请求。单独点击节点测试时核对目的站点和节点选择。复制诊断摘要后检查剪贴板，不应含用户输入、地址、日志和凭据。
- Android 分别验证通知开关关闭、系统权限被拒和通知通道关闭。定时失败通知只显示通用提示。撤回同意后确认停止定时更新和网络监听，移除提醒。重启后核验订阅失败状态加密保存，成功后清除。
- iOS 检查前台诊断和连接状态。模拟 WebKit 内容进程退出，检查页面恢复和运行中的扩展状态。补录真实设备截图与操作视频。

## 数据流核查表

| 数据 | 当前用途和位置 | 提交前复查 |
| --- | --- | --- |
| 订阅地址、凭证及节点配置 | 移动端主配置在设备上用 AES‑256‑GCM 加密。请求订阅时会访问指定提供方。 | 备份和旧文件、缓存、失效密钥、订阅错误信息、手动导出与删除 |
| IP、端口、域名、DNS、连接流量 | 内核在本机处理。远程节点和 DNS 服务商会看到相应流量。 | 传输加密、实际接收方、日志最小化、按地区披露 |
| 应用列表、日志与统计 | Android 按需读取可启动应用和保留最近 30 天用量。运行时最多保留 300 条日志摘要。 | 验证设备外传输、缓存与删除行为 |
| 规则与测速 | 规则更新访问配置来源，延迟和故障切换会访问 www.gstatic.com，下载测速访问 speed.cloudflare.com。 | 确认频率、控制方式、出口 IP、耗流量提示和服务商条款 |

## 审核备注草稿

请在提交前补入实际可用的审核专用配置交付方式。下列步骤不依赖登录。请勿使用内置直连示例演示 VPN。

**中文**

Luma 使用系统 VPN 和用户提供的加密节点。请先阅读隐私说明，可以选择暂不同意并重新查看。接受后，在 Android 的订阅管理中添加审核专用 HTTPS 订阅，读取、保存并设为使用中。iOS 在断开 VPN 时同样可在订阅管理中读取、保存并选择审核配置。回到概览，点「连接 VPN」并接受系统 VPN 授权。连接后可以查看实时速率和策略组，切换节点。请使用概览中的电源按钮断开，在帮助中撤回同意。应用不销售或提供网络接入服务。

**English**

Luma uses the system VPN with an encrypted node supplied by the user. No account is needed. Review the disclosure. You can decline and reopen it. After accepting, add the private review subscription under Profiles on Android, fetch it, save and activate it. On iOS, disconnect before adding, refreshing or switching profiles under Profiles. Tap Connect VPN on the overview and approve the system VPN prompt. Inspect live rates, open the proxy groups and select a node. Disconnect from the overview. Open Help to withdraw consent. Luma does not sell or provide network access. The built-in direct example cannot establish a store-build VPN session.

## 提交时重新核对的官方资料

- [Apple 审核指南 5.4](https://developer.apple.com/app-store/review/guidelines/#vpn-apps) 和 [Packet Tunnel 适用范围 TN3120](https://developer.apple.com/documentation/technotes/tn3120-expected-use-cases-for-network-extension-packet-tunnel-providers)
- [Apple 隐私标签](https://developer.apple.com/app-store/app-privacy-details/) 和 [加密出口合规](https://developer.apple.com/help/app-store-connect/manage-app-information/overview-of-export-compliance/)
- [Google Play VpnService 政策](https://support.google.com/googleplay/android-developer/answer/12564964) 和 [用户数据政策](https://support.google.com/googleplay/android-developer/answer/10144311)
- [Google Play 目标 API 级别](https://developer.android.com/google/play/requirements/target-sdk) 和 [Android 16 KB 内存页](https://developer.android.com/guide/practices/page-sizes)
- [GPLv3 原文](https://www.gnu.org/licenses/gpl-3.0.html) 和 [mihomo 上游许可](https://github.com/MetaCubeX/mihomo/blob/v1.19.35/LICENSE)
