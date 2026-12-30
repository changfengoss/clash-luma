package app.luma.client;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.LinkProperties;
import android.net.VpnService;
import android.os.*;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import mobile.Mobile;
import mobile.TunnelObserver;
import org.json.JSONObject;

public final class ProxyVpn extends VpnService {
    static final String STATE = "{\"action\":\"state\"}";
    static final String START = "app.luma.client.START";
    static final String STOP = "app.luma.client.STOP";
    static final String REPLY = "reply";
    private static final String CANCELLED = "{\"error\":\"VPN 已停止或授权已撤销\"}";
    // One worker across service instances, so a delayed stop can never close a newer FD.
    private static final ExecutorService queue = Executors.newSingleThreadExecutor();
    private final Handler main = new Handler(Looper.getMainLooper());
    private volatile Object session, descriptor;
    private static volatile Object pending, connected;
    private static volatile String phase = "idle";
    private static volatile int attempt;
    private static volatile int refreshes;
    private static volatile int repairs;
    static boolean active() { return connected != null; }
    static boolean starting() { return pending != null && pending != connected; }
    private ConnectivityManager.NetworkCallback callback;
    private RecoveryPolicy link;
    private volatile boolean wifiReady;
    private volatile String transport = "";

    private static String transportKind(NetworkCapabilities caps) {
        if (caps == null || !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                || caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_CAPTIVE_PORTAL)) return "";
        boolean wifi = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI);
        boolean cell = caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR);
        boolean ethernet = caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET);
        if ((wifi ? 1 : 0) + (cell ? 1 : 0) + (ethernet ? 1 : 0) != 1) return "";
        return wifi ? "wifi" : cell ? "cellular" : "wired";
    }
    private Runnable retry, handover;
    private volatile int pathRevision;
    private boolean restarting;

    private static volatile ProxyVpn instance;
    @Override public void onCreate() {
        super.onCreate();
        instance = this;
    }

    @Override public void onTrimMemory(int level) {
        super.onTrimMemory(level);
        if (session != null && RecoveryPolicy.memoryPressure(level)) Mobile.trimMemory();
    }

    static String state(Context context) throws Exception { return state(context, STATE); }

    // Recheck on resume/revocation, not on every statistics poll. The actual
    // connect path always calls prepare again before starting the service.
    private static volatile Boolean authorized;
    static void invalidateAuthorization() { authorized = null; }

    static String state(Context context, String request) throws Exception {
        JSONObject status = new JSONObject(Mobile.call(request));
        ProxyVpn vpn = instance;
        if (vpn != null && active() && Build.VERSION.SDK_INT >= 29) {
            try {
                boolean always = vpn.isAlwaysOn(), locked = vpn.isLockdownEnabled();
                status.put("alwaysOn", always).put("lockdown", locked);
            } catch (RuntimeException unavailable) {
                // An unavailable OEM setting stays unknown, never "off".
            }
        }
        if (!active() && authorized == null) {
            try { authorized = VpnService.prepare(context) == null; }
            catch (RuntimeException unavailable) { /* Unknown permission stays neutral. */ }
        }
        return status.put("vpnAuthorized", active() ? Boolean.TRUE : authorized).put("recoveryEnabled", Recovery.enabled(context))
            .put("pathStatus", SubscriptionUpdates.networkStatus())
            .put("unmeteredOnly", SubscriptionUpdates.restrictUpdates(context))
            .put("waitingForUnmetered", SubscriptionUpdates.waitingForUnmetered())
            .put("alertsEnabled", SubscriptionUpdates.enabled(context))
            .put("alertsBlocked", SubscriptionUpdates.blocked(context))
            .put("vpnPhase", phase).put("recoveryAttempt", attempt)
            .put("refreshes", refreshes).put("repairs", repairs).toString();
    }

    static String label(Context context) {
        boolean en = Privacy.english(context);
        switch (phase) {
            case "offline": return en ? "Waiting for network" : "等待网络恢复";
            case "refreshing": return en ? "Switching networks" : "切换网络中";
            case "recovering": return (en ? "Reconnecting " : "正在重连 ") + attempt + "/3";
            case "connecting": return en ? "Connecting" : "连接中";
            case "failed": return en ? "Disconnected · Open Luma" : "连接中断 · 请打开 Luma";
            case "online": return en ? "VPN connected" : "VPN 已连接";
            default: return en ? "Disconnected" : "未连接";
        }
    }

    private static void reply(ResultReceiver receiver, String body) {
        if (receiver == null) return;
        Bundle result = new Bundle();
        result.putString(REPLY, body);
        receiver.send(0, result);
    }

    private Notification notification() {
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class),
            PendingIntent.FLAG_IMMUTABLE);
        PendingIntent disconnect = PendingIntent.getService(this, 1,
            new Intent(this, ProxyVpn.class).setAction(STOP), PendingIntent.FLAG_IMMUTABLE);
        boolean en = Privacy.english(this);
        boolean retry = "recovering".equals(phase);
        Intent route = new Intent(Intent.ACTION_VIEW, android.net.Uri.parse("luma://quick/route"), this, MainActivity.class)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        Notification.Builder builder = new Notification.Builder(this, "vpn")
            .setSmallIcon(android.R.drawable.ic_lock_lock).setContentTitle("Luma VPN")
            .setContentText(label(this)).setContentIntent(open).setOngoing(true).setOnlyAlertOnce(true)
            .setVisibility(Notification.VISIBILITY_PRIVATE);
        if ("online".equals(phase)) {
            builder.addAction(android.R.drawable.ic_menu_directions, en ? "Switch node" : "切换节点",
                PendingIntent.getActivity(this, 3, route, PendingIntent.FLAG_IMMUTABLE));
        }
        return builder.addAction(android.R.drawable.ic_delete, retry ? (en ? "Cancel retry" : "取消重连")
            : (en ? "Disconnect" : "断开"), disconnect).build();
    }

    private void foreground() {
        getSystemService(NotificationManager.class).createNotificationChannel(
            new NotificationChannel("vpn", "VPN", NotificationManager.IMPORTANCE_LOW));
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(1, notification(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED);
        } else startForeground(1, notification());
    }

    // A language change does not change the tunnel phase.
    static void refreshLanguage() {
        ProxyVpn vpn = instance;
        if (vpn != null && vpn.session != null) vpn.updateNotification();
    }

    private void publish(String next) {
        if (session == null || (phase.equals(next) && !"recovering".equals(next))) return;
        phase = next;
        LumaWidget.refresh(this);
        updateNotification();
    }

    private void updateNotification() {
        try { getSystemService(NotificationManager.class).notify(1, notification()); }
        catch (SecurityException denied) { /* Android 13+ notifications can be disabled. */ }
    }

    private void watchNetwork(Object token) {
        // The app is excluded from its own VPN. Do not tear down the virtual
        // interface simply because an underlying network disappeared.
        link = new RecoveryPolicy();
        transport = "";
        wifiReady = false;
        callback = new ConnectivityManager.NetworkCallback() {
            @Override public void onLost(Network network) {
                if (token != session) return;
                int loss = link.lost(network);
                if (loss != 0) { transport = ""; publishWifi(false); }
                pausePath(loss);
            }
            private void publishWifi(boolean ready) {
                if (wifiReady == ready) return;
                wifiReady = ready;
                queue.execute(() -> { if (session == token) Mobile.setWifiReady(ready); });
            }
            private void pausePath(int revision) {
                if (revision == 0) return;
                pathRevision = revision;
                if (handover != null) main.removeCallbacks(handover);
                if (!restarting && connected == token) {
                    publish("offline");
                    Object fd = descriptor;
                    queue.execute(() -> {
                        if (session == token && fd == descriptor && pathRevision == revision)
                            Mobile.networkUnavailable();
                    });
                }
            }
            @Override public void onAvailable(Network network) {
                if (token != session) return;
                if (!link.owns(network)) { transport = ""; publishWifi(false); }
                scheduleRefresh(link.available(network));
            }
            @Override public void onCapabilitiesChanged(Network network, NetworkCapabilities caps) {
                if (session != token) return;
                String previous = transport;
                if (link.owns(network)) {
                    transport = transportKind(caps);
                    boolean ready = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                            && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
                            && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                            && !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_CAPTIVE_PORTAL);
                    publishWifi(ready);
                }
                int revision = link.capabilities(network,
                        caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_CAPTIVE_PORTAL),
                        caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED));
                if (link.offline()) pausePath(revision);
                else if (revision != 0) scheduleRefresh(revision);
                else if (!previous.equals(transport) && link.owns(network) && connected == token && phase.equals("online")) {
                    final String kind = transport;
                    queue.execute(() -> {
                        if (session == token && connected == token && phase.equals("online") && kind.equals(transport))
                            Mobile.setTransport(kind);
                    });
                }
            }
            @Override public void onLinkPropertiesChanged(Network network, LinkProperties properties) {
                if (token != session) return;
                scheduleRefresh(link.properties(network, properties.getLinkAddresses(), properties.getDnsServers()));
            }
            private void scheduleRefresh(int revision) {
                if (revision == 0) return;
                if (link.offline()) { pausePath(revision); return; }
                pathRevision = revision;
                if (handover != null) main.removeCallbacks(handover);
                if (restarting || connected != token) return;
                Object fd = descriptor;
                publish("refreshing");
                // Invalidate in-flight measurements before the new path settles.
                queue.execute(() -> {
                    if (session == token && fd == descriptor && pathRevision == revision)
                        Mobile.networkUnavailable();
                });
                handover = () -> queue.execute(() -> {
                    if (session != token || fd != descriptor || pathRevision != revision) return;
                    Mobile.networkChanged();
                    Mobile.setTransport(transport);
                    main.post(() -> {
                        if (session == token && descriptor == fd && !restarting && link.current(revision)) {
                            refreshes++;
                            publish("online");
                        }
                    });
                });
                main.postDelayed(handover, 600);
            }
        };
        try {
            ConnectivityManager cm = getSystemService(ConnectivityManager.class);
            cm.registerDefaultNetworkCallback(callback, main);
            Network initial = cm.getActiveNetwork();
            if (initial != null) { link.available(initial); transport = transportKind(cm.getNetworkCapabilities(initial)); }
            else link.lost(null);
        } catch (RuntimeException unavailable) {
            // A missing monitor should not block a user-initiated connection.
        }
    }

    @Override public int onStartCommand(Intent intent, int flags, int id) {
        ResultReceiver receiver = intent == null ? null : intent.getParcelableExtra(REPLY);
        boolean always = false;
        if (Build.VERSION.SDK_INT >= 29) {
            try { always = isAlwaysOn(); } catch (RuntimeException unavailable) { /* fall back to opt-in recovery */ }
        }
        boolean sticky = always || Recovery.enabled(this);
        String action = intent == null ? null : intent.getAction();
        if (STOP.equals(action) || (intent == null && !sticky)) {
            shutdown(receiver);
            stopSelf(id);
            return START_NOT_STICKY;
        }
        if (!Privacy.accepted(this)) {
            shutdown(null);
            reply(receiver, "{\"error\":\"请先阅读并同意隐私说明\"}");
            stopSelf(id);
            return START_NOT_STICKY;
        }
        if (session != null) {
            reply(receiver, "{\"error\":\"VPN 已经启动或正在连接\"}");
            return sticky ? START_STICKY : START_NOT_STICKY;
        }
        if (action != null && !START.equals(action) && !SERVICE_INTERFACE.equals(action)) {
            stopSelf(id);
            return START_NOT_STICKY;
        }
        Object token = new Object();
        session = pending = token;
        phase = "connecting";
        LumaWidget.refresh(this);
        repairs = refreshes = attempt = 0;
        restarting = intent == null && !always;
        if (!restarting) Recovery.disarm(this);
        try {
            foreground();
            watchNetwork(token);
        } catch (RuntimeException error) {
            shutdown(null);
            stopSelf(id);
            reply(receiver, "{\"error\":\"系统拒绝启动前台服务，请回到应用并重新授权 VPN\"}");
            return START_NOT_STICKY;
        }
        if (restarting) scheduleRecovery(token);
        else establish(token, receiver, false);
        return sticky ? START_STICKY : START_NOT_STICKY;
    }

    // Failure notifications and retries are tied to both a service session
    // and a descriptor. Ignore stale callbacks from a previous interface.
    private void scheduleRecovery(Object token) {
        if (token != session) return;
        descriptor = null;
        if (handover != null) main.removeCallbacks(handover);
        restarting = true;
        connected = token; // the user can cancel even during a sticky restart
        queue.execute(() -> {
            if (token != session) return;
            int reserved;
            try { reserved = Recovery.reserve(this, VpnService.prepare(this) == null); }
            catch (RuntimeException e) { reserved = 0; }
            final int n = reserved;
            main.post(() -> {
                if (token != session) return;
                if (n == 0) { failed(token); return; }
                attempt = n;
                publish("recovering");
                retry = () -> {
                    if (token == session) establish(token, null, true);
                };
                main.postDelayed(retry, RecoveryPolicy.delay(n));
            });
        });
    }

    private void failed(Object token) {
        if (session != token) return;
        shutdown(null);
        phase = "failed";
        LumaWidget.refresh(this);
        stopSelf();
    }

    // Never propagate a Java exception across the native opener callback.
    private long openTunnel(Builder builder, Object token, Object fd) {
        try {
            if (session != token || descriptor != fd || VpnService.prepare(this) != null) return -1;
            try (ParcelFileDescriptor tun = builder.establish()) {
                if (tun == null || session != token || descriptor != fd) return -1;
                return tun.detachFd();
            }
        } catch (Exception ignored) { return -1; }
    }

    private void establish(Object token, ResultReceiver receiver, boolean repair) {
        Object fd = new Object();
        descriptor = fd;
        queue.execute(() -> {
            boolean transientFailure = false;
            try {
                if (session != token || VpnService.prepare(this) != null ||
                        (repair && !Recovery.enabled(this))) throw new IllegalStateException();
                Privacy.configure(this);
                // The tile and automatic recovery can bypass MainActivity.
                // Check before replacing a device, even if permission exists.
                if (BuildPolicy.STORE) {
                    String check = Mobile.call("{\"action\":\"vpnCheck\"}");
                    if (!new JSONObject(check).optBoolean("ok")) {
                        main.post(() -> {
                            if (session != token || descriptor != fd) { reply(receiver, CANCELLED); return; }
                            failed(token);
                            reply(receiver, check);
                        });
                        return;
                    }
                }
                Builder builder = new Builder().setSession("Luma").setMtu(1400)
                    .addAddress("10.63.0.1", 30).addAddress("fd63:1::1", 126)
                    .addRoute("0.0.0.0", 0).addRoute("::", 0).addDnsServer("10.63.0.2");
                AppScope.apply(this, builder);
                if (Build.VERSION.SDK_INT >= 29) builder.setMetered(false);
                if (session != token) { reply(receiver, CANCELLED); return; }
                transientFailure = repair;
                TunnelObserver observer = () -> queue.execute(() -> main.post(() -> {
                    if (session == token && descriptor == fd) scheduleRecovery(token);
                }));
                if (repair) {
                    // Keep the original replacement-first recovery sequence.
                    try (ParcelFileDescriptor tun = builder.establish()) {
                        if (tun == null || session != token) throw new IllegalStateException();
                        Mobile.stop();
                        if (session != token) throw new IllegalStateException();
                        Mobile.startFD(tun.detachFd(), observer);
                    }
                } else {
                    // Cold start may need remote rule data. Keep the existing
                    // network until the core can actually accept packets.
                    Mobile.startTunnel(() -> openTunnel(builder, token, fd), observer);
                }
                if (session == token && descriptor == fd) Mobile.setWifiReady(wifiReady);
                main.post(() -> {
                    if (session != token || descriptor != fd) { reply(receiver, CANCELLED); return; }
                    restarting = false;
                    connected = token;
                    if (repair) repairs++;
                    attempt = 0;
                    Recovery.arm(this);
                    publish(link.offline() ? "offline" : "online");
                    if (link.offline()) queue.execute(() -> {
                        if (session == token && descriptor == fd && phase.equals("offline"))
                            Mobile.networkUnavailable();
                    });
                    else queue.execute(() -> { if (session == token && descriptor == fd && phase.equals("online")) Mobile.setTransport(transport); });
                    if (receiver != null) queue.execute(() -> sendState(receiver, token));
                });
            } catch (Exception e) {
                boolean missing = e instanceof android.content.pm.PackageManager.NameNotFoundException;
                boolean retryable = transientFailure && !(e instanceof SecurityException);
                // Only expose known, redacted engine errors to the WebView.
                String message = e.getMessage();
                boolean geo = "缺少地区数据，请在概览重新启动并选择下载方式".equals(message);
                boolean config = "内核校验失败，请检查节点、规则与所需数据文件".equals(message);
                main.post(() -> {
                    if (session != token || descriptor != fd) { reply(receiver, CANCELLED); return; }
                    if (retryable) { scheduleRecovery(token); return; }
                    failed(token);
                    reply(receiver, missing ? "{\"error\":\"应用列表已变化，请检查设置中的分应用代理\"}" :
                            geo ? "{\"error\":\"缺少地区数据，请在概览重新启动并选择下载方式\"}" :
                            config ? "{\"error\":\"内核校验失败，请检查节点、规则与所需数据文件\"}" :
                            "{\"error\":\"启动失败，请检查 VPN 授权和配置\"}");
                });
            }
        });
    }

    private void sendState(ResultReceiver receiver, Object token) {
        try { reply(receiver, session == token ? state(this) : CANCELLED); }
        catch (Exception error) { reply(receiver, CANCELLED); }
    }

    private void shutdown(ResultReceiver receiver) {
        Object old = session;
        if (old != null) {
            session = descriptor = null;
            link = null;
            if (pending == old) pending = null;
            if (connected == old) connected = null;
            phase = "idle";
            LumaWidget.refresh(this);
            attempt = 0;
            Recovery.disarm(this);
            if (handover != null) main.removeCallbacks(handover);
            if (retry != null) main.removeCallbacks(retry);
            if (callback != null) {
                try { getSystemService(ConnectivityManager.class).unregisterNetworkCallback(callback); }
                catch (RuntimeException ignored) { }
                callback = null;
            }
            stopForeground(STOP_FOREGROUND_REMOVE);
            queue.execute(Mobile::stop);
        } else if (pending == null) Recovery.disarm(this);
        if (receiver != null) queue.execute(() -> sendState(receiver, null));
    }

    @Override public void onRevoke() {
        invalidateAuthorization();
        Object revoked = session;
        main.post(() -> {
            if (session == revoked) { shutdown(null); stopSelf(); }
        });
    }

    @Override public void onDestroy() {
        if (instance == this) instance = null;
        shutdown(null);
        super.onDestroy();
    }
}
