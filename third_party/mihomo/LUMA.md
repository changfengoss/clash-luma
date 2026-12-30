# Luma 对 mihomo 的本地修改

本目录随 Luma 分发，保留上游 GPL-3.0 许可。源码基于 [MetaCubeX/mihomo v1.19.35](https://github.com/MetaCubeX/mihomo/tree/v1.19.35)。从已校验的 Go 模块提取构建所需的源码、模块文件、证书、协议定义和许可文件，省略上游测试、发布工具和 CI 资源。Luma 根目录的 go.mod 使用针对该版本的 replace 指向本目录，无需额外运行补丁命令。

2026-12-21 的本地修改见 [luma-concurrency.patch](luma-concurrency.patch)。修改以同一版本的上游模块为基准。未改动 Go 模块缓存。

- adapter/inbound 中的认证例外和允许、拒绝网段列表在重载时复制并原子替换。监听器可在处理新连接时读取稳定的列表。
- adapter/outboundgroup 中的 Selector、URLTest 和 Fallback 使用原子读写来保存和读取节点选择。Fallback 仅在选择仍未发生变化时清除失效节点。URLTest 在更新候选节点时串行访问内部缓存。
- tunnel/tunnel.go 对工作模式使用原子访问。
- log/log.go 对日志级别使用原子访问。

0.8.0 增加 [luma-direct.patch](luma-direct.patch)。在 adapter/outbound/direct.go 中提供默认关闭的进程级原子开关，DIRECT 和 COMPATIBLE 出口在创建时记录该会话的设置，按需拒绝 TCP 拨号、UDP 套接字及相关 UDP 解析。constant/adapters.go 定义专用错误，tunnel/tunnel.go 将该错误作为终止条件，防止拒绝后继续重试。该补丁以应用并发修复后的版本为基础。只作用于运行中的内核，不更改操作系统防火墙。

1.1.0-beta.3 增加 [luma-validation.patch](luma-validation.patch)。Android 离线保存使用 config.ValidateRawConfig。每次解析单独传递选项，涵盖逻辑子规则、规则提供器、DNS 和嗅探器。仅返回规则集条目数，并在返回前释放临时配置。启动和运行中替换仍使用完整 ParseRawConfig。内核地区库下载改为每次 15 秒超时，检查 HTTP 状态，传输完成后原子替换文件，并提供可识别的下载错误。该下载改动适用于使用此内核的所有版本。

1.1.0-beta.4 在上述补丁后增加 [luma-geo-download.patch](luma-geo-download.patch)。config.InspectRawConfig 收集本次解析实际使用的地区库，返回临时出站节点和提供器，下载结束后释放。Android 初始化时设置 geodata.SetExternalDownloads(true)，由 Luma 在应用内启动流程中按用户选择的线路下载。其余平台继续采用内核原有流程。

1.1.0-beta.10 增加 [luma-traffic.patch](luma-traffic.patch)。tunnel/statistic 在纳入流量总计的 TCP 和 UDP 连接建立时通知本地观察器，在连接离开时仅结算一次。统计逻辑使用内核已有的原子计数，不保存数据包。Android 上按用户选择异步查询应用归属，其他平台仅按出站节点汇总。

在 Luma 根目录运行 `go test -race -count=5 ./internal/engine` 可重复检查节点与模式切换以及在本机监听期间重载规则集。升级内核时请先检查上游是否已修复，再决定是否保留补丁。

上游 Go 模块校验值为 `h1:rXnZaSUqbnq4DJ30zrYkatcN+y25HvyuRJJHy/OJKU0=`。本地修改版与该原始校验值不同，变更记录及压缩包校验文件用于区分它们。

1.1.0-beta.12 增加 [luma-resources.patch](luma-resources.patch)。component/resource/fetcher.go 使用原子变量公开资源更新时间和处理阶段，串行处理手动及定时拉取。rules/provider/provider.go 通过读写锁替换规则策略，在分流和刷新同时发生时读取完整的策略快照。资源状态接口不包含下载链接或原始错误。

1.1.0-beta.18 增加 [luma-store.patch](luma-store.patch)。在前述补丁之后应用。Bootstrap.RuleCounts 允许离线校验在同一次解析中检查实际策略组与规则集条数，临时配置仍需释放，不用于连接。

- common/convert 解析 VLESS 和 VMess 分享链接失败时不再打印含有账号和令牌的链接或解析错误。Luma 在本地提供脱敏的位置提示。 同时保留 Trojan 分享链接中的 WebSocket Host 参数。

Beta 24 的节点合并在 common/convert/util.go 增加 IsGeneratedUserAgent，识别链接转换器随机生成的 WebSocket User-Agent，避免重复扫描同一链接时多出节点。

2026-12-30 在 Beta 27 公开源码时补记 [luma-import.patch](luma-import.patch)。此补丁记录之前已应用的两处转换器改动。失败日志不再输出原始分享链接及解析器错误，WebSocket 转换保留不含换行符的 Host，并提供识别随机默认 User-Agent 的方法。另恢复上游 [kcptun 许可](transport/kcptun/LICENSE.md)。

按本文列出的顺序在原始模块上应用全部八个补丁，可还原本目录保留的上游文件。使用仓库根目录的 `python3 scripts/audit_notices.py --replay` 可在临时目录核验。
