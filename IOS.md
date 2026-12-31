# iOS 完整版自签与真机验证

GitHub 不分发通用 IPA。完整工程包含主应用、Packet Tunnel 网络扩展和桌面小组件。自签使用你自己的 Apple 开发团队和设备，不需要把签名资料交给项目。个人免费团队安装的预览版只适合体验界面、导入与测速，无法代替系统 VPN 的真机验证。

## 准备

1. 在 Mac 安装 Xcode 和对应 iOS SDK、XcodeGen、Go 及 [iOS 构建依赖](GUIDE.md#ios)。在 Xcode 的 Accounts 登录具有 Network Extensions 和 App Groups 权限的 Apple Developer Program 付费团队。参见 [Apple 能力对照表](https://developer.apple.com/support/compare-memberships/) 和 [Network Extensions](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.developer.networking.networkextension)。
2. 连接并解锁测试手机，信任这台 Mac，在手机「设置 → 隐私与安全性 → 开发者模式」确认开启，按 iOS 提示重启并确认。在 Xcode 的 Devices and Simulators 中等待设备就绪。仅在自己的开发设备上启用。
3. 在仓库根目录先运行下列未签名编译。命令会生成 Xcode 工程，编译和检查未签名的真机资源。首次运行可能下载依赖。修改生成工程的设置会在下次生成时被覆盖。

```sh
bash scripts/ios-beta.sh --check
xcrun devicectl list devices
```

## 注册标识并签名

用自己的唯一标识替换下方示例。主应用用 `$LUMA_ID`，扩展用 `$LUMA_ID.tunnel`、`$LUMA_ID.widget`，三个目标共享 `group.$LUMA_ID`。主应用和隧道均需 Network Extensions 下的 Packet Tunnel 及 Keychain Sharing（`$(AppIdentifierPrefix)$(LUMA_ID).vault`）。保证三个目标使用同一个 Team 和匹配的开发描述文件。不要把签名证书、个人 Team ID、设备标识或配置提交到 Git。

已有相应描述文件可直接运行以下命令，再将输出的 Device build 路径作为 APP 用于安装。

```sh
export LUMA_ID=com.example.myproxy LUMA_TEAM_ID="YOUR_TEAM_ID"
bash scripts/ios-beta.sh --device
```

首次允许 Xcode 向 Apple 注册设备、申请或更新描述文件时，可在完成上面的 --check 后执行以下步骤。用 Xcode 中的设备 UDID 替换占位符。使用独立构建目录，核验通过后再安装。

```sh
export LUMA_ID=com.example.myproxy LUMA_TEAM_ID="YOUR_TEAM_ID"
DEVICE='YOUR_DEVICE_UDID'
OUT="$(mktemp -d)"
xcodebuild -project ios/Luma.xcodeproj -scheme Luma -configuration Debug \
  -destination "platform=iOS,id=$DEVICE" -derivedDataPath "$OUT" \
  LUMA_ID="$LUMA_ID" DEVELOPMENT_TEAM="$LUMA_TEAM_ID" \
  -allowProvisioningUpdates -allowProvisioningDeviceRegistration build &&
APP="$OUT/Build/Products/Debug-iphoneos/Luma.app" &&
python3 scripts/verify-ios.py "$APP" "$LUMA_ID" "$LUMA_TEAM_ID" &&
xcrun devicectl device install app --device "$DEVICE" "$APP"
```

## 在手机上验证

- 打开 Luma，系统若提示信任开发者，先核对是你自己的签名身份。导入自有配置，点击连接，允许系统添加 VPN 配置。核对系统 VPN 状态、规则命中、实际连通性和断开后的网络恢复。另测锁屏、Wi-Fi 与蜂窝切换、小组件和重启恢复。仅看到节点延迟不能确认 VPN 生效。
- 若提示描述文件不匹配，检查团队权限、App Groups 和两个扩展标识，更新描述文件后重新签名。若无法启动隧道，先检查系统 VPN 授权及扩展签名，保留脱敏错误。不要通过删除扩展或权限绕过检查。
- 更新前备份并验证配置。拉取审阅过的新版本，沿用相同团队、标识和共享组重新编译签名安装。描述文件过期后也需要重签。切换标识或从预览版迁移时可能需要手动重新导入。自签版不从 GitHub 安装更新。
