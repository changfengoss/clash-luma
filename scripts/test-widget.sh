#!/bin/bash
# Exercise the same snapshot model as the app and extensions without an App Group.
set -euo pipefail
cd "$(dirname "$0")/.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cat > "$work/main.swift" <<'SWIFT'
import Foundation

let now = Date(timeIntervalSinceReferenceDate: 10000)
let legacy = try JSONDecoder().decode(WidgetStatus.self, from: Data(#"{"connected":true,"updated":10000}"#.utf8))
precondition(legacy.label(at: now, zh: true).contains("已连接"))
precondition(legacy.label(at: now.addingTimeInterval(1799), zh: false).contains("connected"))
precondition(legacy.label(at: now.addingTimeInterval(1800), zh: true).contains("过期"))
precondition(legacy.label(at: now.addingTimeInterval(-61), zh: false).contains("expired"))
let offline = WidgetStatus(connected: false, updated: now, waiting: false)
precondition(offline.label(at: now, zh: false).contains("disconnected"))
let pending = WidgetStatus(connected: true, updated: now, waiting: true)
let data = try JSONEncoder().encode(pending)
let object = try JSONSerialization.jsonObject(with: data) as! [String: Any]
precondition(Set(object.keys) == ["connected", "updated", "waiting"])
let restored = try JSONDecoder().decode(WidgetStatus.self, from: data)
precondition(restored.label(at: now, zh: true).contains("等待网络"))
precondition(restored.label(at: now.addingTimeInterval(1801), zh: false).contains("expired"))
print("Widget migration, status, clock skew, expiry and stored fields OK")
SWIFT
xcrun --sdk macosx swiftc ios/WidgetStatus.swift "$work/main.swift" -o "$work/widget-test"
"$work/widget-test"
