package app.luma.client;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.Looper;
import mobile.Mobile;
import org.json.JSONObject;

// Process-scoped. No activity, subscription URL or profile name is retained.
final class SubscriptionUpdates extends ConnectivityManager.NetworkCallback {
    private static final String CHANNEL = "subscription-updates";
    private static final int ALERT = 12;
    private static volatile SubscriptionUpdates current;
    private static final Handler main = new Handler(Looper.getMainLooper());
    private final HandlerThread thread = new HandlerThread("LumaNetwork");
    private final Context app;
    private final ConnectivityManager cm;
    private volatile String path = "unknown";
    private Network network;
    private volatile boolean unmetered;
    private volatile boolean unmeteredOnly;
    private int count;
    private boolean registered;

    private SubscriptionUpdates(Context context) {
        app = context.getApplicationContext();
        cm = app.getSystemService(ConnectivityManager.class);
        unmeteredOnly = restrictUpdates(app);
    }

    static void start(Context c) {
        SubscriptionUpdates monitor = new SubscriptionUpdates(c);
        current = monitor;
        monitor.begin();
    }

    private void begin() {
        try {
            network = cm.getActiveNetwork();
            NetworkCapabilities initial = network == null ? null : cm.getNetworkCapabilities(network);
            path = describe(network, initial);
            unmetered = isUnmetered(initial);
        } catch (RuntimeException ignored) { path = "unknown"; }
        Mobile.startBackground(canSchedule(), total -> main.post(() -> {
            if (current != this || !Privacy.accepted(app)) return;
            count = (int)total;
            publish();
        }));
        thread.start();
        Handler handler = new Handler(thread.getLooper());
        try {
            cm.registerDefaultNetworkCallback(this, handler);
            registered = true;
            // Re-read after registration in case the network vanished in between.
            handler.post(() -> {
                if (current != this) return;
                try {
                    Network active = cm.getActiveNetwork();
                    change(active, active == null ? null : cm.getNetworkCapabilities(active));
                } catch (RuntimeException ignored) { /* callbacks remain registered */ }
            });
        } catch (RuntimeException unavailable) {
            change(network, null);
            thread.quitSafely();
        }
    }

    static void stop(Context c) {
        SubscriptionUpdates monitor = current;
        current = null;
        if (monitor != null) {
            if (monitor.registered) {
                try { monitor.cm.unregisterNetworkCallback(monitor); }
                catch (RuntimeException ignored) { }
            }
            monitor.thread.quitSafely();
        }
        c.getSystemService(NotificationManager.class).cancel(ALERT);
        Mobile.pauseBackground();
    }

    static String networkStatus() {
        SubscriptionUpdates monitor = current;
        return monitor == null ? "unknown" : monitor.path;
    }

    private static String describe(Network n, NetworkCapabilities caps) {
        if (n == null) return "offline";
        if (caps == null) return "unknown";
        if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_CAPTIVE_PORTAL)) return "portal";
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) ? "validated" : "unverified";
    }

    private static boolean isUnmetered(NetworkCapabilities caps) {
        return caps != null && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED);
    }

    private boolean canSchedule() { return UpdatePolicy.allows(path, unmeteredOnly, unmetered); }

    static boolean restrictUpdates(Context context) {
        return prefs(context).getBoolean("unmeteredUpdates", false);
    }

    static boolean waitingForUnmetered() {
        SubscriptionUpdates monitor = current;
        return monitor != null && monitor.unmeteredOnly && !monitor.unmetered;
    }

    static void setUnmeteredOnly(Context context, boolean enabled) throws Exception {
        if (!Privacy.accepted(context)) throw new SecurityException();
        if (!prefs(context).edit().putBoolean("unmeteredUpdates", enabled).commit())
            throw new java.io.IOException();
        SubscriptionUpdates monitor = current;
        if (monitor != null) monitor.applyPolicy(enabled);
    }

    private synchronized void applyPolicy(boolean enabled) {
        boolean was = canSchedule();
        unmeteredOnly = enabled;
        if (current == this && was != canSchedule()) Mobile.setScheduleOnline(canSchedule());
    }

    private synchronized void change(Network next, NetworkCapabilities caps) {
        if (current != this) return;
        boolean was = canSchedule();
        network = next;
        path = describe(next, caps);
        unmetered = isUnmetered(caps);
        if (was != canSchedule() && current == this) Mobile.setScheduleOnline(canSchedule());
    }

    @Override public void onAvailable(Network next) {
        // API 26+ delivers capabilities immediately after availability. Hold
        // an offline scheduler until we know whether Wi-Fi requires sign-in.
        if (!next.equals(network) && unmeteredOnly) change(next, null);
        else network = next;
    }
    @Override public void onCapabilitiesChanged(Network next, NetworkCapabilities caps) {
        if (next.equals(network)) change(next, caps);
    }
    @Override public void onLost(Network old) {
        if (old.equals(network)) change(null, null);
    }

    private static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences("local-privacy", Context.MODE_PRIVATE);
    }

    static boolean enabled(Context c) { return prefs(c).getBoolean("alerts", false); }
    static boolean blocked(Context c) {
        NotificationManager manager = c.getSystemService(NotificationManager.class);
        NotificationChannel channel = manager.getNotificationChannel(CHANNEL);
        return !manager.areNotificationsEnabled() ||
            (channel != null && channel.getImportance() == NotificationManager.IMPORTANCE_NONE);
    }
    static String setEnabled(Context context, boolean value) throws Exception {
        if (!Privacy.accepted(context)) throw new SecurityException();
        prefs(context).edit().putBoolean("alerts", value).apply();
        SubscriptionUpdates monitor = current;
        if (monitor != null) main.post(() -> {
            if (current == monitor) monitor.publish();
        });
        return new JSONObject().put("enabled", value).put("blocked", blocked(context)).toString();
    }

    private void publish() {
        NotificationManager manager = app.getSystemService(NotificationManager.class);
        if (!enabled(app) || count == 0 || !Privacy.accepted(app)) {
            manager.cancel(ALERT);
            return;
        }
        if (blocked(app)) return;
        boolean en = Privacy.english(app);
        manager.createNotificationChannel(new NotificationChannel(CHANNEL,
            en ? "Subscription updates" : "订阅更新", NotificationManager.IMPORTANCE_DEFAULT));
        PendingIntent open = PendingIntent.getActivity(app, ALERT,
            new Intent(app, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE);
        Notification n = new Notification.Builder(app, CHANNEL)
            .setSmallIcon(android.R.drawable.stat_notify_sync_noanim)
            .setContentTitle(en ? "Subscription update failed" : "订阅更新失败")
            .setContentText(en ? "Previous settings kept. Open Luma to retry." : "已保留上次的配置，打开应用查看并重试。")
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setOnlyAlertOnce(true).setContentIntent(open).setAutoCancel(true).build();
        try { manager.notify(ALERT, n); } catch (SecurityException denied) { /* in-app alerts remain */ }
    }
}
