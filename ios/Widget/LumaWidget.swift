import SwiftUI
import WidgetKit

struct Entry: TimelineEntry {
    let date: Date
    let snapshot: WidgetStatus?
    let zh: Bool
}

struct Provider: TimelineProvider {
    func placeholder(in context: Context) -> Entry { Entry(date: Date(), snapshot: nil, zh: WidgetStatus.chinese) }
    func getSnapshot(in context: Context, completion: @escaping (Entry) -> Void) {
        completion(Entry(date: Date(), snapshot: WidgetStatus.read(), zh: WidgetStatus.chinese))
    }
    func getTimeline(in context: Context, completion: @escaping (Timeline<Entry>) -> Void) {
        let entry = Entry(date: Date(), snapshot: WidgetStatus.read(), zh: WidgetStatus.chinese)
        var entries = [entry]
        if let status = entry.snapshot {
            let stale = status.updated.addingTimeInterval(WidgetStatus.lifetime)
            if stale > entry.date && status.updated <= entry.date {
                entries.append(Entry(date: stale, snapshot: status, zh: entry.zh))
            }
        }
        completion(Timeline(entries: entries, policy: .after(entry.date.addingTimeInterval(WidgetStatus.lifetime))))
    }
}

struct NetworkCard: View {
    @Environment(\.widgetFamily) var family
    let entry: Entry
    private var zh: Bool { entry.zh }
    private let background = Color(red: 0.12, green: 0.12, blue: 0.25)
    private let actions = URL(string: "luma://quick/actions")!
    private let route = URL(string: "luma://quick/route")!

    @ViewBuilder private var lastSeen: some View {
        if let status = entry.snapshot {
            Text(status.label(at: entry.date, zh: zh)).font(.caption).privacySensitive()
        } else {
            Text(zh ? "点按打开 Luma" : "Open Luma").font(.caption)
        }
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: 7) {
            Label("Luma", systemImage: "shield.lefthalf.filled").font(.headline)
            lastSeen
            if let status = entry.snapshot, status.updated <= entry.date {
                Text(status.updated, style: .relative).font(.caption2).foregroundColor(.secondary).privacySensitive()
            }
            if family == .systemMedium {
                HStack(spacing: 14) {
                    Link(zh ? "切换节点" : "Nodes", destination: route)
                    Link(zh ? "快捷操作" : "Actions", destination: actions)
                    Link(zh ? "场景" : "Scenes", destination: URL(string: "luma://quick/scenes")!)
                    Link("DNS", destination: URL(string: "luma://quick/dns")!)
                }.font(.subheadline.bold()).foregroundColor(.mint).lineLimit(1)
            } else {
                Text(zh ? "快捷操作  ›" : "Quick actions  ›").font(.caption.bold()).foregroundColor(.mint)
            }
        }.foregroundColor(.white).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
            .minimumScaleFactor(0.75).widgetURL(actions)
    }

    @ViewBuilder private var lockCard: some View {
        VStack(alignment: .leading, spacing: 3) {
            Label("Luma", systemImage: "shield.lefthalf.filled").font(.headline)
            lastSeen
        }.minimumScaleFactor(0.8).widgetURL(actions)
    }

    @ViewBuilder var body: some View {
        if family == .accessoryRectangular {
            if #available(iOS 17.0, *) { lockCard.containerBackground(for: .widget) { Color.clear } }
            else { lockCard }
        } else if #available(iOS 17.0, *) {
            content.containerBackground(for: .widget) { background }
        } else {
            content.padding(14).background(background)
        }
    }
}

@main
struct LumaWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: WidgetStatus.kind, provider: Provider()) { NetworkCard(entry: $0) }
            .configurationDisplayName("Luma")
            .description(Text(WidgetStatus.chinese ? "状态与快捷操作" : "Status and shortcuts"))
            .supportedFamilies([.systemSmall, .systemMedium, .accessoryRectangular])
    }
}
