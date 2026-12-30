package app.luma.client;

import android.app.PendingIntent;
import android.content.Intent;
import android.net.VpnService;
import android.os.*;
import android.service.quicksettings.Tile;
import android.service.quicksettings.TileService;
import android.widget.Toast;
import org.json.JSONObject;

public final class QuickTile extends TileService {
    private final Handler main = new Handler(Looper.getMainLooper());
    // Both services live in the same app process. Refresh on VPN changes and
    // when the shade opens, without a one-second polling loop.
    private static java.lang.ref.WeakReference<QuickTile> visible = new java.lang.ref.WeakReference<>(null);
    private boolean listening;
    static void statusChanged() {
        QuickTile tile = visible.get();
        if (tile != null) tile.main.post(tile::refresh);
    }

    private void refresh() {
        if (!listening) return;
        try {
            Tile tile = getQsTile();
            if (tile == null) return;
            boolean pending = ProxyVpn.starting(), active = ProxyVpn.active();
            String label = ProxyVpn.label(this);
            tile.setLabel("Luma VPN");
            tile.setContentDescription("Luma VPN · " + label);
            if (Build.VERSION.SDK_INT >= 29) tile.setSubtitle(label);
            tile.setState(pending ? Tile.STATE_UNAVAILABLE : active ? Tile.STATE_ACTIVE : Tile.STATE_INACTIVE);
            tile.updateTile();
        } catch (RuntimeException unavailable) { /* The shade may have closed. */ }
    }

    @Override public void onStartListening() {
        listening = true;
        visible = new java.lang.ref.WeakReference<>(this);
        refresh();
    }
    @Override public void onStopListening() {
        listening = false;
        if (visible.get() == this) visible.clear();
    }
    @Override public void onDestroy() {
        onStopListening();
        super.onDestroy();
    }
    @Override public void onClick() {
        if (isLocked()) unlockAndRun(this::toggle);
        else toggle();
    }

    // Tile actions can finish without ever creating the main WebView.
    private String failure(String message) {
        if (!Privacy.english(this)) return message;
        switch (message) {
            case "VPN 已停止或授权已撤销": return "VPN stopped or permission revoked.";
            case "请先阅读并同意隐私说明": return "Open Luma to review the privacy notice.";
            case "VPN 已经启动或正在连接": return "VPN is already connected or connecting.";
            case "系统拒绝启动前台服务，请回到应用并重新授权 VPN": return "Open Luma and grant VPN permission again.";
            case "应用列表已变化，请检查设置中的分应用代理": return "The app list changed. Check per-app routing in Settings.";
            case "缺少地区数据，请在概览重新启动并选择下载方式": return "Missing geo data. Start from Home to choose a download method.";
            case "内核校验失败，请检查节点、规则与所需数据文件": return "Core validation failed. Check nodes, rules and required data files.";
            default: return "VPN operation failed. Check permission and your profile in Luma.";
        }
    }

    private void toggle() {
        if (ProxyVpn.starting()) return;
        boolean stop = ProxyVpn.active();
        try {
            if (!stop && (!Privacy.accepted(this) || VpnService.prepare(this) != null)) { openApp(); return; }
            Intent intent = new Intent(this, ProxyVpn.class).setAction(stop ? ProxyVpn.STOP : ProxyVpn.START);
            intent.putExtra(ProxyVpn.REPLY, new ResultReceiver(main) {
                @Override protected void onReceiveResult(int code, Bundle result) {
                    refresh();
                    try {
                        String error = new JSONObject(result.getString(ProxyVpn.REPLY)).optString("error");
                        if (!error.isEmpty()) Toast.makeText(QuickTile.this, failure(error), Toast.LENGTH_LONG).show();
                    } catch (Exception ignored) { }
                }
            });
            if (stop) startService(intent);
            else startForegroundService(intent);
        } catch (RuntimeException restricted) { openApp(); }
    }

    private void openApp() {
        Intent intent = new Intent(this, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        if (Build.VERSION.SDK_INT >= 34) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 2, intent, PendingIntent.FLAG_IMMUTABLE));
        } else startActivityAndCollapse(intent);
    }
}
