package app.luma.client;

import android.app.PendingIntent;
import android.appwidget.AppWidgetManager;
import android.appwidget.AppWidgetProvider;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.widget.RemoteViews;

// Only opens a local sheet. Neither external intents nor launcher taps can
// consent to capture, select a node or change VPN state on the user's behalf.
public final class LumaWidget extends AppWidgetProvider {
    private static void link(Context c, RemoteViews view, int id, String target, String text) {
        Intent open = new Intent(Intent.ACTION_VIEW, Uri.parse("luma://quick/" + target), c, MainActivity.class)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        view.setTextViewText(id, text);
        view.setOnClickPendingIntent(id, PendingIntent.getActivity(c, id, open, PendingIntent.FLAG_IMMUTABLE));
    }

    @Override public void onUpdate(Context c, AppWidgetManager host, int[] ids) {
        try {
            if (ids.length == 0) return;
            RemoteViews view = new RemoteViews(c.getPackageName(), R.layout.luma_widget);
            boolean en = Privacy.english(c);
            link(c, view, R.id.widget_status, "actions", "Luma  ·  " + ProxyVpn.label(c));
            link(c, view, R.id.widget_route, "route", en ? "Nodes" : "换节点");
            link(c, view, R.id.widget_scenes, "scenes", en ? "Scenes" : "场景");
            link(c, view, R.id.widget_dns, "dns", "DNS");
            host.updateAppWidget(ids, view);
        } catch (RuntimeException ignored) { /* The launcher may have removed the widget. */ }
    }

    static void refresh(Context c) {
        QuickTile.statusChanged();
        try {
            AppWidgetManager host = AppWidgetManager.getInstance(c);
            if (host != null) new LumaWidget().onUpdate(c, host, host.getAppWidgetIds(new ComponentName(c, LumaWidget.class)));
        } catch (RuntimeException ignored) { /* Never interfere with VPN recovery. */ }
    }
}
