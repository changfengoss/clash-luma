# Luma 商店文案草稿 · 1.1.0-beta.28

这份文案描述准备提交的移动端。提交前按目标商店实测功能并核定名称、商标、地区和分类。截图目录 previews 使用演示数据和模拟原生接口，仅供排版参考。

## Google Play · 简体中文

**名称**　Luma

**简短说明**　使用自己的配置连接 VPN，选择节点、管理多份订阅，按应用和规则分流。

**详情**

在 Luma 中导入可信的 HTTPS 订阅或本地配置。选择要使用的节点，按规则分流，或指定哪些应用使用 VPN。可以在同一台设备上切换多份配置，查看连接和最近 30 天的本地流量统计。通过网络诊断查看连接状态，也可以开启订阅定时更新失败的提醒，并将定时下载限制到非计费网络。

VPN 是 Luma 的核心功能。获得你的同意和 Android 系统授权后，Luma 使用 VpnService 建立虚拟网络接口，处理选中应用的 IP 流量和 DNS 请求。发送到支持的远程代理节点的流量使用加密传输。内核会阻止直连和直连回退。排除的应用和 VPN 断开后的流量不受此保护，DNS 行为取决于配置。

Luma 不提供节点、带宽或网络服务套餐。你需要自己有权使用的加密节点和配置。订阅、规则提供方和你选择的接入服务可能收到相关请求。测速消耗流量，自动更新可关闭。建议先阅读隐私政策，核实服务商和当地适用要求。

## Google Play · English

**Name**　Luma

**Short description**　Connect to your own VPN nodes. Manage profiles, routes and per-app access.

**Description**

Import an HTTPS subscription or a local profile from a trusted source. Select a node, use routing rules or choose which apps to include. Switch between profiles, inspect connections and review 30 days of local traffic totals. Check connection status in Network diagnostics and opt in to alerts when scheduled subscription updates fail. You can limit scheduled downloads to unmetered networks.

VPN connectivity is the core function. With your consent and Android permission, Luma uses VpnService to create a virtual network interface and handle selected apps’ IP traffic and DNS queries. It uses encrypted connections to supported remote proxy nodes. The core blocks direct routes and direct fallback. This does not protect excluded apps or traffic after disconnection. DNS behavior depends on your configuration.

Bring your own authorized configuration with a supported encrypted node. Luma supplies no servers, bandwidth or service plans. Subscription, rule and network providers may receive relevant requests. Tests consume data. You can disable scheduled updates. Review the privacy policy, provider practices and local requirements before connecting.

## App Store · 简体中文

**名称**　Luma

**副标题**　用自己的配置连接 VPN

**详情**

导入可信的配置，查看策略组，选择节点，并在概览中连接或断开 VPN。可以查看实时速率，断开后可管理多份配置、搜索名称和手动更新订阅。配置文件保存在设备上，使用设备密钥加密。

Luma 使用系统 VPN 扩展处理网络流量。请自备有使用权的加密节点，核实节点和 DNS 服务商。内核拦截直连和直连回退。保护范围不包括隧道外的流量。Luma 不提供节点或套餐。修改配置前请备份原始文件。

## App Store · English

**Name**　Luma

**Subtitle**　VPN with your own profile

**Description**

Import a trusted profile, inspect proxy groups, choose a node and connect or disconnect from the overview. Watch live transfer rates. Disconnect to search, switch or edit profiles and refresh subscriptions manually. A device key protects locally stored profiles.

Luma handles traffic through a system VPN extension. Bring an authorized encrypted node and review your node and DNS providers. The core blocks direct routes and direct fallback. Traffic outside the tunnel is not protected. Luma supplies no servers or plans. Keep a secure copy of the original before editing.

## 上线前补齐

- 运营主体、隐私联系人、生效日期、支持网址、隐私政策网址、条款网址、对应源码及构建说明网址。
- 按机型实拍并脱敏。Android 包内的模拟截图为 1296 × 2304，iPhone 为 1320 × 2868。若支持 iPad，另备对应尺寸截图。勿使用真实订阅、密钥、域名历史或用户流量。
- 按 [审核清单](REVIEW.md) 准备审核专用配置和视频，不把访问地址放进公开商店文案。
