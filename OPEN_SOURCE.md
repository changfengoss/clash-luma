# Luma 开源与分发检查

Beta 27 只公开源码。下面记录工程核对的范围，无法替代法律审查或商店审核。

## 源码与许可

| 组件 | 仓库中的依据 | 维护要求 |
| --- | --- | --- |
| Luma | [GNU GPL 第 3 版](LICENSE)、[构建指南](GUIDE.md#从源码构建)、[版本信息](release.json) | 保留许可文本和修改记录。 |
| mihomo v1.19.35 | [原许可](third_party/mihomo/LICENSE)、[补丁顺序及上游校验和](third_party/mihomo/LUMA.md) | 根模块通过本地替换引用此源码。更新时先重放补丁，再比较保留的文件。 |
| Go 依赖和移动端绑定 | [go.mod](go.mod)、[go.sum](go.sum)、[第三方声明](desktop/THIRD_PARTY_NOTICES.txt) | 以根目录构建所选版本为准，核对替换、传递依赖和子目录声明。 |
| jsQR 1.4.0 | [修改后的代码](cmd/luma/ui/jsQR.js)、[上游项目](https://github.com/cozmo/jsQR)、第三方声明中的 Apache 2.0 文本 | 保留多码识别改动说明。 |

本轮在根模块锁定 go-lzo 的 [ad21c35a1111](https://github.com/rasky/go-lzo/commit/ad21c35a1111)。该版上游 README 将许可写明为 GPL-2.0-or-later，保留了 LICENSE.gpl 原文。内核目录的原始 go.mod 和 go.sum 用于溯源，请从 Luma 根目录构建。

本轮补入 go-iptables、mieru、compress、mihomo、restls-client-go、utls 相关声明，并恢复 kcptun 的许可。mihomo 的 faketcp 目录说明代码改自 [tcpraw](https://github.com/xtaci/tcpraw)，一并收录其许可。嵌入的 CA 证书和桌面更新验证公钥用于验证，不能替代发行私钥。

## 可复核的检查

在仓库根目录使用 Python 3.11+、Git、Go 和 Node.js。首次检查可能从 Go 模块代理下载依赖和指定版本的上游源码。

```sh
python3 scripts/version.py
go mod verify
python3 scripts/audit_notices.py --replay
python3 scripts/test-public.py
python3 scripts/public_source.py --index
```

- 依赖检查读取 Windows 和 Linux 的 amd64、macOS 的 amd64 与 arm64、Android 的 arm、arm64 与 amd64、iOS 的 arm64 共八种构建目标。核对 Go 模块版本、包目录及其上级中的许可证和声明原文。单独核对 gomobile 桥接依赖。标准库、jsQR 和 tcpraw 另检声明标记。补丁检查在临时目录重放，不修改模块缓存。
- 公开检查按源码清单检查文件、链接、私钥标记、常见凭据、本机目录及节点和订阅链接。`--index` 同时核对暂存区的路径和文件内容。打包在 Git 工作区中执行相同检查，源码解压目录则仅按源码清单检查。仅把明确需要的文件加入暂存区。
- 规则扫描可能漏报。对即将公开的干净目录另跑 `gitleaks dir . --redact=100`，人工检查图标、测试样例、补丁、证书用途和提交身份。已有历史的仓库还要检查全部待推送的提交。不要上传带真实配置的截图、日志、运行数据、签名材料、私钥、安装包或授权记录。误泄露时按[安全说明](SECURITY.md)处理。

## 以后分发二进制前

为每项构建保留对应的源码快照、依赖版本、修改记录、许可与可执行的构建说明，核对实际产物包含的组件及用户获取源码的方式。特别复核 [GPLv3 第 5、6、10 条](https://www.gnu.org/licenses/gpl-3.0.html)、其他组件的义务和各渠道附加条款。源码公开本身不能证明签名、安装限制或数字版权管理条款兼容。详细步骤见[发行指南](RELEASE.md)与[商店审核准备清单](store/REVIEW.md)。

App Store 与 Google Play 的上架计划均排除中国大陆。商店配置须在各自后台单独核实。GitHub 公开源码不设置相同的商店地区筛选。
