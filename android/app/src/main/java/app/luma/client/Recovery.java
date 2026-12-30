package app.luma.client;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.SystemClock;
import java.io.IOException;

final class Recovery {
    private static SharedPreferences preferences(Context context) {
        return context.getSharedPreferences("vpn-recovery", Context.MODE_PRIVATE);
    }

    static boolean enabled(Context context) {
        return preferences(context).getBoolean("enabled", false);
    }

    static synchronized void setEnabled(Context context, boolean enabled) throws IOException {
        if (ProxyVpn.active() || ProxyVpn.starting() || !Privacy.accepted(context) ||
                !preferences(context).edit().clear().putBoolean("enabled", enabled).commit())
            throw new IOException();
    }

    static synchronized void disarm(Context context) {
        preferences(context).edit().remove("armed").remove("since").remove("attempts").apply();
    }

    static synchronized void arm(Context context) {
        if (enabled(context) && Privacy.accepted(context))
            preferences(context).edit().putBoolean("armed", true).apply();
    }

    // Called only on the serial service worker. This flag alone never starts
    // the VPN: Android must first restart this service or report a broken TUN.
    static synchronized int reserve(Context context, boolean authorized) {
        SharedPreferences prefs = preferences(context);
        if (!RecoveryPolicy.mayRestore(enabled(context), prefs.getBoolean("armed", false),
                Privacy.accepted(context), authorized)) return 0;
        long now = SystemClock.elapsedRealtime();
        long start = prefs.getLong("since", now);
        int n = RecoveryPolicy.next(start, prefs.getInt("attempts", 0), now);
        if (n == 0 || !prefs.edit().putLong("since", n == 1 ? now : start)
                .putInt("attempts", n).commit()) return 0;
        return n;
    }
}
