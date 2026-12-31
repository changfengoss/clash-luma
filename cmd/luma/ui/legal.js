'use strict'
// Shared by the offline viewer and the static pages in store/.
const LumaLegal = {
  zh: {
    headline: '连接前，请先了解数据去向',
    intro: 'Luma 使用系统 VPN 接管你选择的网络流量。我们不提供节点，你可以自行选择服务商。',
    rows: [
      [
        'shield',
        '流量与 DNS',
        '连接期间，内核在设备上处理目标地址、DNS 查询和流量。商店版阻止内核直连，兼容版可按规则直连。隧道外的流量不受保护。节点和解析服务商能看到相关请求。',
      ],
      [
        'file',
        '配置与诊断',
        '订阅地址及节点凭据加密保存在本机。连接详情和最近 300 条日志摘要留在内存。本机保留近 31 天用量。Android 可读取应用列表，可选的分应用统计默认关闭。',
      ],
      [
        'gauge',
        '外部请求',
        '订阅及规则更新会访问你指定的地址。延迟检测和下载测速会访问 Google 和 Cloudflare。启用定时功能后，后台也可能发起请求。',
      ],
    ],
    privacy: '隐私政策',
    terms: '使用条款',
    accept: '同意并继续',
    decline: '暂不同意',
    paused: '尚未启用 VPN',
    pauseNote:
      '未取得同意时，Luma 不会启动内核、获取订阅或连接 VPN。你可以退出应用，或重新查看说明。',
    review: '重新查看说明',
    withdraw: '撤回同意',
    leave: '关闭',
    change: 'English',
    notice: '更改语言会重新载入界面。请先保存正在编辑的内容。',
    privacyBody: [
      [
        '适用范围',
        '本说明适用于 Luma 移动端 1.1.0-beta.29。Luma 是使用自有配置的网络客户端，不提供代理节点，无需创建账号。',
      ],
      [
        'VPN 与网络数据',
        '仅在你同意并授予系统 VPN 权限后，Luma 才能在本机处理经过隧道的数据包、目标域名和 IP、DNS 查询、端口及连接元数据，用于执行路由、安全连接和故障处理。我们不出售用户数据，不将 VPN 数据用于广告、跟踪、画像或其他目的，也不向第三方披露用户数据用于这些目的。没有第三方广告和分析 SDK。',
      ],
      [
        '可选的 WebDAV 同步',
        '只有你发起同步或启用前台检查时，Luma 才会使用 HTTPS 联系你填写的 WebDAV 目录。服务器收到账号、应用密码、网络地址和加密文件，可见文件大小和访问时间。配置和订阅凭据在设备端使用单独的同步密码加密。两种密码均不写入设置。开启检查后，连接信息和应用密码在本次界面内存中保留。最近同步时间和比对摘要保存在本机。关闭检查不会删除云端文件，请在服务器上自行管理。',
      ],
      [
        '由你选择的服务',
        'iOS 和 Google Play 版阻止内核的直连及直连回退。独立 Android 兼容版可按规则直连。DNS、订阅请求、排除的应用和断开后的流量可能走系统网络。节点、DNS 及订阅提供方会收到完成请求所需的流量、地址和可能包含凭证的订阅链接，并可能看到 IP 或域名。Android 的订阅、规则更新和健康检查可在后台执行。定时下载可设置为仅使用系统标记的非计费网络。iOS 在本机加密保存多份配置，订阅仅在断开 VPN 后手动更新。请审查提供方的政策。加密 DNS 预填 Cloudflare，可自定义。加密隧道无法替代 HTTPS。',
      ],
      [
        '社区版更新与自愿支持',
        'Android 社区版仅在手动检查或开启每日提醒后访问 GitHub 获取公开版本。下载由你确认。打开赞助说明会在外部浏览器访问 GitHub。服务方可见网络地址，不上传配置、节点或设备标识。',
      ],
      [
        '可选操作',
        '点击「扫一扫」时会申请相机权限，只在本机识别二维码。Luma 不保存或上传相机画面和所选图片。拒绝授权后仍可选图或手动输入。选择文件时仅访问你指定的内容。Android 分应用路由在本机查询可启动的应用名称和包名，选择结果留在本机。延迟检测和诊断使用 www.gstatic.com，节点检测失败后诊断会复测 cp.cloudflare.com。智能选路可访问这两个站点、www.msftconnecttest.com 或你指定的 HTTPS 站点。启用智能选路后，连接期间会定期及在换网后通过候选节点检测，包括在后台。一键诊断可能额外查询该域名的 DNS。下载测速使用 speed.cloudflare.com。仅在你点击检测时，Luma 才通过当前节点访问 Cloudflare 的 IPv4 和 IPv6 地址，临时显示出口 IP 与国家或地区，结果不写入日志和诊断摘要。手动下载地区库或开启每周自动更新后，按所选线路访问 GitHub，连接中断时可能通过同一路线重试一次。可续传的部分文件以本地缓存形式保留，超过七天不再复用。测试服务会看到出口 IP，测速会消耗流量。',
      ],
      [
        '网络场景、查询与小组件',
        '场景保存在本机。自动切换按授权的网络类型或启动事件触发，不读取 Wi-Fi 名称。主动查询会将域名交给当前配置的 DNS 服务。会话记录默认关闭，开启后只在内存保留最近 60 条内核接管的 DNS 请求摘要，包括域名、时间、类型、响应状态及耗时。停止记录或停止代理可清空。主屏幕和锁屏小组件可能在锁屏时可见。iOS 在共享容器保存上次连接状态、是否等待网络和更新时间，撤回同意时会清除这份记录。小组件和系统快捷入口不显示域名、订阅或节点名。',
      ],
      [
        '编辑草稿和测试连接',
        '编辑期间可在本机加密暂存一份草稿，可能包含订阅地址、节点凭据和未填完的表单。草稿不参与备份和同步。保存、放弃或主动删除后清除，超过 24 小时会在下次检查时清理。只有点「测试连接」才会通过表单中的节点请求 www.gstatic.com。复制脱敏提示会把问题位置与修复建议写入系统剪贴板。',
      ],
      [
        '本地保存与删除',
        '主配置文件使用设备密钥保护。连接详情和最近 300 条日志摘要只在内存中保留，日志可清空。本机按配置保留最近 31 天的每日流量。节点用量和主动测速样本只留在内存中。Android 10 及以上按需开启应用统计，系统在本机查询连接所属应用，应用用量仅在当前连接中保留。导出的明文 CSV 仅含日期和字节数。定时备份使用独立密码加密，最多保留 3 份，关闭后保留已有副本。密码不写入设置，程序退出后需重新开启。每份订阅在本机最多保留 5 个旧版本，随配置删除或订阅地址变更而清除，不随备份导出。偏好、分应用设置、缓存和统计未全部加密。配置保留到你删除或清除应用数据时。卸载前可先在系统中关闭始终开启 VPN。自行导出的备份需要单独删除。Android 在本机加密保存订阅更新失败的类别、时间、次数和重试状态，定时更新失败的系统通知默认关闭。内核启停、配置重载和网络刷新计数只保留在内存中。诊断摘要仅在点击复制时写入系统剪贴板，包含版本、连接状态、保护设置、失败类别、运行时长和计数，不含订阅地址、节点名和日志。请在分享前检查内容。',
      ],
      [
        '你的选择',
        '你可关闭自动更新、测速、自动连接或系统 VPN 授权。断开 VPN 后，在帮助中撤回同意，后台任务随之停止，已保存的配置继续留在本机。需要协助时，请使用分发方提供的支持渠道，不要发送订阅地址或密钥。',
      ],
    ],
    termsBody: [
      [
        '自备配置',
        '你需要提供有权使用的配置，并遵守所在地法律和网络管理要求。仅导入可信来源，确认服务商的使用条款和费用。',
      ],
      [
        '网络行为',
        '直连保护仅覆盖内核处理的连接，无法在系统 VPN 断开后阻断网络。路由、DNS、后台更新、测速和自动切换会改变网络路径或消耗流量。我们不承诺匿名性、节点性能或持续联网。Android 系统阻断功能可能使部分应用离线。',
      ],
      [
        '预览版与备份',
        '本版本用于测试。升级、卸载或更换设备前，请在支持导出的设备上创建并妥善保管加密备份。设备密钥丢失时，本机配置可能无法恢复。',
      ],
      [
        '开源许可',
        'Luma 和内嵌的 mihomo 使用 GNU GPL 第 3 版。此条款不限制开源许可赋予的权利。匹配版本源码、修改补丁、许可证及第三方声明应随发行渠道提供。',
      ],
    ],
  },
  en: {
    headline: 'Before you connect',
    intro:
      'Luma uses the system VPN to route the traffic you select. Bring your own profile and provider.',
    rows: [
      [
        'shield',
        'Traffic and DNS',
        'While connected, the device processes destinations, DNS requests and traffic. Store builds block direct routes in the core. Compatibility builds may connect directly. Traffic outside the tunnel is not protected. Your node and DNS providers can see relevant requests.',
      ],
      [
        'file',
        'Profiles and diagnostics',
        'URLs and node credentials are encrypted on this device. Connection details and up to 300 log summaries stay in memory. Daily totals stay here for 31 days. Android reads app names locally. Per-app usage is opt-in.',
      ],
      [
        'gauge',
        'External requests',
        'Updates contact your subscription and rule sources. Tests contact Google and Cloudflare. Scheduled features may also run in the background.',
      ],
    ],
    privacy: 'Privacy policy',
    terms: 'Terms of use',
    accept: 'Agree and continue',
    decline: 'Not now',
    paused: 'VPN is off',
    pauseNote:
      'Without your consent, Luma will not start the core, fetch subscriptions or connect the VPN. You can leave or review the information again.',
    review: 'Review again',
    withdraw: 'Withdraw consent',
    leave: 'Close',
    change: '简体中文',
    notice: 'Changing language reloads the interface. Save any edits first.',
    privacyBody: [
      [
        'Scope',
        'This notice covers Luma mobile 1.1.0-beta.29. Luma is a client for your own configurations. It does not supply servers or require an account.',
      ],
      [
        'VPN traffic',
        'After you agree and grant system permission, Luma processes tunnel packets, destinations, IP addresses, DNS queries, ports and connection metadata locally for routing, connectivity and troubleshooting. We do not sell user data, use VPN data for ads, tracking, profiling or unrelated purposes, or disclose it to third parties for those purposes. Luma includes no advertising or analytics SDK.',
      ],
      [
        'Optional WebDAV sync',
        'Luma contacts your WebDAV collection over HTTPS only when you request it or enable foreground checks. The service receives the account, app password, network address and encrypted files. File sizes and timestamps are visible. A separate sync password encrypts profiles and subscription credentials on your device. Neither password is written to settings. Checks retain connection details and the app password in memory for this interface session. A timestamp and comparison digests are stored locally. Manage remote files on your server. Turning off checks does not delete them.',
      ],
      [
        'Providers you choose',
        'iOS and Google Play builds block direct routes and direct fallback in the core. Standalone Android builds can use direct routes. DNS, subscription requests, excluded apps and traffic after disconnection may use the system network. Your node, DNS and subscription providers receive the traffic, addresses and subscription credentials needed for your requests and may see IP addresses or domain names. Android can update subscriptions and rules and run health checks in the background. Scheduled downloads can be limited to networks Android marks as unmetered. iOS encrypts multiple profiles locally and supports manual subscription updates while disconnected. Review provider policies. You can replace the suggested Cloudflare encrypted DNS address. Use HTTPS even inside an encrypted tunnel.',
      ],
      [
        'Community updates and voluntary support',
        'The community APK checks public releases on GitHub only on request or with daily checks enabled. Downloads require confirmation. The support guide opens GitHub in your browser. GitHub can see the network address. Luma sends no profiles, nodes or device identifiers.',
      ],
      [
        'Optional features',
        'Scan QR requests camera access on demand. QR codes are decoded on this device. Luma does not save or upload camera frames or selected images. You can decline access and choose an image or type the URL. We read only the files you select. Per-app VPN on Android queries launchable app names and package IDs locally and stores selections on this device. Latency tests and diagnostics use www.gstatic.com. Diagnostics may retry at cp.cloudflare.com. Smart selection can use either site, www.msftconnecttest.com or a custom HTTPS endpoint. When enabled, smart selection tests candidates periodically and after network changes while connected, including in the background. Diagnostics may also resolve this hostname. Download tests use speed.cloudflare.com. On request, Luma contacts Cloudflare over IPv4 and IPv6 through the selected node to show its exit IP and country or region temporarily. Results stay out of logs and diagnostics. Manual downloads and optional weekly region updates contact GitHub via the selected route and may retry once via the same route after an interruption. Partial data may be cached locally for resumption. Files older than seven days are not reused. These services see the exit IP. Tests consume data.',
      ],
      [
        'Scenes, DNS and widgets',
        'Scenes stay on this device. Opt-in triggers use network type or startup events without reading Wi-Fi names. Manual lookups use the current DNS configuration. Recording is off by default. When enabled it keeps up to 60 intercepted DNS summaries in memory, including names, timestamps, record types, response codes and latency. Stop recording or stop the proxy to clear them. Home and Lock Screen widgets may be visible on a locked device. iOS stores the last VPN status, network waiting flag and update time in the shared container. Withdrawing consent clears this record. Widgets and system shortcuts show no domains, subscriptions or node names.',
      ],
      [
        'Drafts and connection tests',
        'One encrypted local draft can include the subscription URL, credentials and unfinished fields. It is excluded from backup and sync. Saving, discarding or deleting clears it. Drafts older than 24 hours are removed at the next check. Test connection sends a request to www.gstatic.com through the node in the form. Copying a redacted report writes issue locations and suggestions to your clipboard.',
      ],
      [
        'Storage and removal',
        'Device keys protect profile files. Connection details and up to 300 log summaries stay in memory. You can clear logs. The device keeps 31 days of daily totals per profile. Node totals and test samples are in memory only. On Android 10 and later you can enable local socket owner lookup to show per-app usage for the current session. Unencrypted CSV reports include only dates and byte counts. Up to three encrypted scheduled backups remain on this device after disabling. The password is not saved in settings. Enable the schedule again after process exit. Up to five older subscription versions stay on this device until you delete the profile or change its URL. Backups exclude these versions. Preferences, app selections, caches and statistics are not all encrypted. Delete profiles or clear app data to remove them. Disable always-on VPN before uninstalling. Exported backups must be removed separately. Android encrypts subscription failure categories, timestamps, counts and retry status on this device. Scheduled failure notifications are off by default. Counts of core starts, stops, configuration reloads and network refreshes stay in memory. Tapping Copy summary writes versions, connection status, protection settings, failure categories, uptime and counters to the system clipboard. It excludes subscription URLs, node names and logs. Review before sharing.',
      ],
      [
        'Your choices',
        'Disable schedules, tests, auto-connect or system VPN permission at any time. Disconnect and withdraw consent from Help to stop background tasks. Saved profiles remain on this device. Contact the distributor through its support channel without sending secrets or subscription URLs.',
      ],
    ],
    termsBody: [
      [
        'Your configuration',
        'Only import trusted profiles you are authorized to use. Follow applicable law, network policies and provider terms. Check any fees before connecting.',
      ],
      [
        'Network behavior',
        'Direct blocking only applies to connections handled by the core and cannot block network access once the system VPN disconnects. Routing, DNS, background updates, tests and failover can change network paths or use data. Anonymity, availability and server performance are not guaranteed. Android lockdown may leave some apps offline.',
      ],
      [
        'Preview and backups',
        'This is a test release. Before upgrading, removing the app or changing devices, keep a secure backup where export is supported. Loss of a device key may make profiles unrecoverable.',
      ],
      [
        'Open source',
        'Luma and its embedded mihomo core use GNU GPL version 3. These terms do not limit rights granted by open-source licenses. Matching source code, patches, licenses and notices should accompany the distribution.',
      ],
    ],
  },
}
if (typeof module !== 'undefined') module.exports = LumaLegal
