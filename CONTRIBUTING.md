# 参与 Luma / Contributing

复现问题时请使用回环地址、保留的示例域名和虚构数据。请先阅读[安全反馈](SECURITY.md)。普通故障请附系统版本、Luma 构建号、复现步骤和预期结果。

1. 每个改动聚焦一个问题。涉及界面时同步维护中英文，检查手机窄屏和桌面键盘操作。
2. 修改依赖时保留上游版权声明，更新 [第三方声明](desktop/THIRD_PARTY_NOTICES.txt)。修改内核时同步补丁及[修改说明](third_party/mihomo/LUMA.md)。仅提交有权按项目许可提供的内容。
3. 使用 Git、Go、Python 3 和 Node.js，在仓库根目录检查改动。

```sh
python3 scripts/version.py
go test ./...
go vet ./...
python3 scripts/test-public.py
python3 scripts/audit_notices.py --replay
python3 scripts/public_source.py --index
```

最后一条命令检查已暂存内容。先选择要提交的文件，核对 `git diff --cached`。需要完整本地回归时参照 [发行操作指南](RELEASE.md) 准备 JDK、Playwright、浏览器和相应平台工具。请在 PR 注明未验证的平台。

Please use synthetic data, keep each change focused, include tests, and state which platforms you verified. Preserve licenses and document any changes to the bundled core. Follow the [security policy](SECURITY.md) for sensitive reports.
