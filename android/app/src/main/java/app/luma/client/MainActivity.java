package app.luma.client;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.Context;
import android.content.BroadcastReceiver;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.net.VpnService;
import android.os.*;
import android.view.WindowInsets;
import android.view.View;
import android.view.WindowInsetsController;
import android.content.res.Configuration;
import android.webkit.*;
import android.widget.FrameLayout;
import android.widget.Toast;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;
import mobile.Mobile;

public final class MainActivity extends Activity {
    private static final int VPN = 11, FILE = 12, NOTIFICATIONS = 13, EXPORT = 14, IMPORT = 15, QR = 16, SAVE_APK = 17;
    private String exporting;
    private volatile String imported;
    private volatile WebView web;
    private int waiting, choosing, alertPermission;
    private static final int ALERTS = 18;
    private static final int SCAN = 19;
    private int scanRequest;
    private boolean resumed;
    private QrCamera scanner;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final Runnable scanTimeout = () -> finishScan("{\"error\":\"扫码超时，请重试或选图\"}");
    private final ExecutorService worker = Executors.newSingleThreadExecutor();

    private final ExecutorService updates = Executors.newSingleThreadExecutor();
    private final CommunityUpdate update = new CommunityUpdate();
    private boolean observingPower;
    private final BroadcastReceiver powerChanges = new BroadcastReceiver() {
        @Override public void onReceive(Context context, Intent intent) { sendPowerState(); }
    };
    private boolean lowPower() {
        PowerManager power = getSystemService(PowerManager.class);
        return power != null && power.isPowerSaveMode();
    }
    private void sendPowerState() {
        if (web != null) web.evaluateJavascript("window.lumaPowerSaving && window.lumaPowerSaving(" + lowPower() + ")", null);
    }

    private void error(String text) { Toast.makeText(this, text, Toast.LENGTH_LONG).show(); }

    private String installLink;
    private boolean loaded, recovered, fallback;
    private final Runnable loadTimeout = () -> {
        if (!loaded && !fallback && !isDestroyed() && !isFinishing()) showCompatibility();
    };

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        // Save flags only. Subscription links, passwords and JS request IDs stay out of saved state.
        state.putBoolean("rendererRetry", recovered);
        state.putBoolean("skipStartup", launchedForLink || fallback);
    }

    private void discardPanel() {
        ui.removeCallbacks(loadTimeout);
        loaded = false;
        waiting = choosing = alertPermission = 0;
        imported = exporting = null;
        finishScan(null);
        WebView old = web;
        web = null;
        if (old != null) {
            if (old.getParent() instanceof android.view.ViewGroup)
                ((android.view.ViewGroup)old.getParent()).removeView(old);
            old.destroy();
        }
    }

    // A system-killed renderer may be recreated once. Never replay a VPN start,
    // permission, file transfer or import after losing the requesting document.
    private void showCompatibility() {
        if (isDestroyed() || isFinishing() || fallback) return;
        fallback = true;
        launchedForLink = true;
        discardPanel();
        boolean en = Privacy.english(this);
        String provider = "Android System WebView";
        try {
            android.content.pm.PackageInfo info = WebView.getCurrentWebViewPackage();
            if (info != null) provider = info.packageName + " " + info.versionName;
        } catch (RuntimeException ignored) {}
        android.app.AlertDialog dialog = new android.app.AlertDialog.Builder(this)
            .setTitle(en ? "Luma interface unavailable" : "无法加载 Luma 界面")
            .setMessage(provider + "\n\n" + (en ?
                "Update Android System WebView or Chrome and retry. Check your current connection in VPN settings." :
                "请更新 Android System WebView 或 Chrome 后重试。当前连接可在系统 VPN 设置中查看或断开。"))
            .setPositiveButton(en ? "Retry" : "重试", (d, which) -> { recovered = true; recreate(); })
            .setNeutralButton(en ? "VPN settings" : "VPN 设置", null)
            .setNegativeButton(en ? "Close" : "关闭", (d, which) -> finish())
            .setOnCancelListener(d -> finish()).show();
        dialog.getButton(android.app.AlertDialog.BUTTON_NEUTRAL).setOnClickListener(v -> {
            try { startActivity(new Intent(android.provider.Settings.ACTION_VPN_SETTINGS)); }
            catch (RuntimeException e) { error(en ? "Open VPN in Settings" : "请手动打开系统 VPN 设置"); }
        });
    }
    private volatile boolean launchedForLink;
    private void handleImport(Intent intent) {
        if (intent == null || (intent.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) return;
        String value = null;
        try {
            if (Intent.ACTION_VIEW.equals(intent.getAction())) value = intent.getDataString();
            else if (Intent.ACTION_SEND.equals(intent.getAction()) && "text/plain".equals(intent.getType()))
                value = intent.getStringExtra(Intent.EXTRA_TEXT);
        } catch (RuntimeException ignored) { return; }
        if (value == null || value.length() > 32768) return;
        installLink = value;
        launchedForLink = true;
        setIntent(new Intent(this, MainActivity.class));
        deliverImport();
    }
    private void deliverImport() {
        if (!loaded || web == null || installLink == null) return;
        final String value = installLink;
        installLink = null;
        web.evaluateJavascript("window.lumaReceive && window.lumaReceive(" + JSONObject.quote(value) + ")", null);
    }
    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        handleImport(intent);
    }

    private FrameLayout frame;
    @Override public void onConfigurationChanged(Configuration configuration) {
        super.onConfigurationChanged(configuration);
        // Keep the WebView (including unsaved imports) when Android changes theme.
        if (web != null && loaded) {
            web.evaluateJavascript("window.lumaSystemTheme && window.lumaSystemTheme(" + systemDark() + ")", null);
        }
    }

    private boolean systemDark() {
        return (getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK)
            == Configuration.UI_MODE_NIGHT_YES;
    }

    @SuppressWarnings("deprecation")
    private void applyAppearance(boolean dark) {
        if (frame == null || web == null || isDestroyed()) return;
        int color = dark ? 0xff131622 : 0xfff5f6fc;
        frame.setBackgroundColor(color);
        web.setBackgroundColor(color);
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController controller = getWindow().getInsetsController();
            int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                     | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
            if (controller != null) controller.setSystemBarsAppearance(dark ? 0 : mask, mask);
        } else {
            View decor = getWindow().getDecorView();
            int mask = View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            int previous = decor.getSystemUiVisibility();
            decor.setSystemUiVisibility(dark ? previous & ~mask : previous | mask);
        }
        if (Build.VERSION.SDK_INT < 35) {
            getWindow().setStatusBarColor(color);
            getWindow().setNavigationBarColor(color);
        }
    }

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        if (state == null) handleImport(getIntent());
        else {
            recovered = state.getBoolean("rendererRetry");
            launchedForLink = recovered || state.getBoolean("skipStartup");
        }
        try { web = new WebView(this); }
        catch (RuntimeException e) { showCompatibility(); return; }
        frame = new FrameLayout(this);
        frame.addView(web);
        setContentView(frame);
        applyAppearance(systemDark());
        frame.setOnApplyWindowInsetsListener((v, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets area = insets.getInsets(WindowInsets.Type.systemBars()
                    | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(area.left, area.top, area.right, area.bottom);
                return WindowInsets.CONSUMED;
            }
            v.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(),
                         insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
            return insets.consumeSystemWindowInsets();
        });
        frame.requestApplyInsets();
        WebSettings prefs = web.getSettings();
        prefs.setJavaScriptEnabled(true);
        prefs.setAllowFileAccess(false);
        prefs.setAllowContentAccess(false);
        prefs.setBlockNetworkLoads(true);
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                return !r.isForMainFrame() || !"file:///android_asset/index.html".equals(r.getUrl().toString());
            }
            @Override public void onPageFinished(WebView v, String url) {
                if (v != web || !"file:///android_asset/index.html".equals(url)) return;
                v.evaluateJavascript("typeof window.lumaReply==='function' && typeof window.lumaReceive==='function' && typeof HTMLDialogElement!=='undefined' && typeof Array.prototype.at==='function'", ready -> {
                    if (v != web || isDestroyed() || isFinishing()) return;
                    if (!"true".equals(ready)) { showCompatibility(); return; }
                    ui.removeCallbacks(loadTimeout);
                    loaded = true;
                    web.evaluateJavascript("window.lumaSystemTheme && window.lumaSystemTheme(" + systemDark() + ")", null);
                    deliverImport();
                    sendPowerState();
                    if (resumed) tryStartup();
                });
            }
            @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail detail) {
                if (v != web) return true;
                discardPanel();
                if (isDestroyed() || isFinishing()) return true;
                if (!recovered) {
                    recovered = launchedForLink = true;
                    recreate();
                } else showCompatibility();
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient());
        web.addJavascriptInterface(new Bridge(), "LumaNative");
        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::back);
        }
        ui.postDelayed(loadTimeout, 25000);
        web.loadUrl("file:///android_asset/index.html");
    }

    private void back() {
        if (web == null) { moveTaskToBack(true); return; }
        web.evaluateJavascript("typeof window.lumaBack === 'function' && window.lumaBack()", used -> {
            if (!isFinishing() && !isDestroyed() && !"true".equals(used)) moveTaskToBack(true);
        });
    }

    @Override public void onBackPressed() { back(); }

    @Override protected void onPause() {
        resumed = false;
        if (scanner != null) finishScan("{}");
        if (observingPower) {
            unregisterReceiver(powerChanges);
            observingPower = false;
        }
        if (web != null) {
            web.evaluateJavascript("window.lumaVisibility && window.lumaVisibility(false)", null);
            web.onPause();
        }
        super.onPause();
    }

    // Only a visible cold launch can consume this opt-in. A return from
    // the background or an explicit disconnect must not trigger a retry.
    @Override protected void onResume() {
        super.onResume();
        ProxyVpn.invalidateAuthorization();
        resumed = true;
        if (web != null) {
            web.onResume();
            if (!observingPower) {
                IntentFilter filter = new IntentFilter(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED);
                if (Build.VERSION.SDK_INT >= 33) registerReceiver(powerChanges, filter, Context.RECEIVER_NOT_EXPORTED);
                else registerReceiver(powerChanges, filter);
                observingPower = true;
            }
            sendPowerState();
            web.evaluateJavascript("window.lumaVisibility && window.lumaVisibility(true)", null);
        }
        if (web == null || !Privacy.accepted(this)) return;
        if (scanRequest != 0 && checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED)
            openScanner();
        if (loaded) tryStartup();
    }

    private void tryStartup() {
        if (!Privacy.accepted(this) || !resumed || web == null || worker.isShutdown()) return;
        worker.execute(() -> {
            try {
                Privacy.configure(this);
                if (!Mobile.takeVPNStartup() || launchedForLink) return;
                runOnUiThread(() -> {
                    if (!resumed || !loaded || launchedForLink || web == null || isDestroyed() || isFinishing() || !Privacy.accepted(this) ||
                            ProxyVpn.active() || ProxyVpn.starting()) return;
                    try {
                        if (VpnService.prepare(this) == null) service(0, true);
                        else error(Privacy.english(this) ? "Tap power to grant VPN permission" : "自动连接需要 VPN 授权，请点击电源按钮");
                    } catch (RuntimeException e) { error(Privacy.english(this) ? "Automatic connection failed. Connect to the VPN manually." : "自动连接失败，请手动开启 VPN"); }
                });
            } catch (Exception ignored) { /* The visible state request reports the error. */ }
        });
    }

    // No background installation. The OS owns confirmation and the user
    // can dismiss it without authorizing a VPN or starting the service.
    private void requestQuickTile(int id) {
        if (Build.VERSION.SDK_INT < 33 || !resumed || isFinishing() || isDestroyed()
                || !Privacy.accepted(this)) {
            reply(id, "{\"tile\":\"manual\"}");
            return;
        }
        try {
            android.app.StatusBarManager bar = getSystemService(android.app.StatusBarManager.class);
            bar.requestAddTileService(new android.content.ComponentName(this, QuickTile.class), "Luma VPN",
                android.graphics.drawable.Icon.createWithResource(this, android.R.drawable.ic_lock_lock),
                getMainExecutor(), result -> {
                    String value;
                    switch (result) {
                        case android.app.StatusBarManager.TILE_ADD_REQUEST_RESULT_TILE_ADDED:
                            value = "added"; break;
                        case android.app.StatusBarManager.TILE_ADD_REQUEST_RESULT_TILE_ALREADY_ADDED:
                            value = "present"; break;
                        case android.app.StatusBarManager.TILE_ADD_REQUEST_RESULT_TILE_NOT_ADDED:
                            value = "cancelled"; break;
                        default: value = "manual";
                    }
                    reply(id, "{\"tile\":\"" + value + "\"}");
                });
        } catch (RuntimeException unavailable) {
            reply(id, "{\"tile\":\"manual\"}");
        }
    }

    private void reply(int id, String data) {
        runOnUiThread(() -> {
            if (web != null && !isDestroyed() && !isFinishing()) {
                if (id == 0) {
                    if (data.contains("\"error\"")) error(Privacy.english(MainActivity.this) ? "Automatic connection failed. Check VPN permission and the profile." : "自动连接失败，请检查 VPN 权限和配置");
                    return;
                }
                web.evaluateJavascript("window.lumaReply && window.lumaReply(" + id + "," + JSONObject.quote(data) + ")", null);
            }
        });
    }

    public final class Bridge {
        @JavascriptInterface public boolean communityBuild() { return BuildPolicy.COMMUNITY; }
        @JavascriptInterface public boolean systemDark() { return MainActivity.this.systemDark(); }
        @JavascriptInterface public void appearance(boolean dark) {
            runOnUiThread(() -> applyAppearance(dark));
        }
        @JavascriptInterface public void request(int id, String body) {
            if (worker.isShutdown() || web == null) return;
            try {
                worker.execute(() -> {
                    try {
                        JSONObject request = new JSONObject(body);
                        String op = request.getString("action");
                        MainActivity app = MainActivity.this;
                        if (op.equals("privacyStatus")) { reply(id, Privacy.status(app)); return; }
                        if (op.equals("language")) {
                            reply(id, Privacy.language(app, request.getString("value")));
                            runOnUiThread(() -> {
                                LumaWidget.refresh(app);
                                ProxyVpn.refreshLanguage();
                            });
                            return;
                        }
                        if (op.equals("privacyConsent")) {
                            reply(id, Privacy.update(app, request.getBoolean("enabled"), request.getInt("revision")));
                            return;
                        }
                        if (!Privacy.accepted(app)) { reply(id, "{\"error\":\"请先阅读并同意隐私说明\"}"); return; }
                        if (op.equals("openSupport")) {
                            runOnUiThread(() -> {
                                try {
                                    startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse("https://github.com/changfengoss/clash-luma/blob/main/SPONSORS.md")));
                                    reply(id, "{}");
                                } catch (RuntimeException unavailable) { reply(id, "{\"error\":\"无法打开浏览器，请复制链接\"}"); }
                            });
                            return;
                        }
                        if (CommunityUpdate.handles(op)) {
                            if (!BuildPolicy.COMMUNITY) { reply(id, "{\"error\":\"此版本不支持应用更新\"}"); return; }
                            // Keep downloads off the VPN, profile and status request queue.
                            updates.execute(() -> {
                                if (!Privacy.accepted(app)) { reply(id, "{\"error\":\"请先阅读并同意隐私说明\"}"); return; }
                                if (op.equals("saveUpdate")) {
                                    runOnUiThread(() -> chooseUpdate(id));
                                } else {
                                    reply(id, update.execute(app, op, body));
                                }
                            });
                            return;
                        }
                        if (op.equals("addTile")) {
                            runOnUiThread(() -> requestQuickTile(id));
                            return;
                        }
                        if (op.equals("refreshPolicy")) {
                            android.content.SharedPreferences prefs = app.getSharedPreferences("interface", MODE_PRIVATE);
                            if (request.has("value")) {
                                String value = request.getString("value");
                                if (!value.equals("auto") && !value.equals("normal") && !value.equals("reduced"))
                                    throw new IllegalArgumentException();
                                if (!prefs.edit().putString("refresh", value).commit()) throw new java.io.IOException();
                            }
                            reply(id, new JSONObject().put("policy", prefs.getString("refresh", "auto"))
                                .put("lowPower", app.lowPower()).toString());
                            return;
                        }
                        try { Privacy.configure(app); }
                        catch (Exception e) { reply(id, "{\"error\":\"无法打开加密配置，已保留原文件\"}"); return; }
                        switch (op) {
                            case "state": reply(id, ProxyVpn.state(app, body)); break;
                            case "unmeteredUpdates":
                                SubscriptionUpdates.setUnmeteredOnly(app, request.getBoolean("enabled"));
                                reply(id, ProxyVpn.state(app));
                                break;
                            case "updateAlerts":
                                boolean enable = request.getBoolean("enabled");
                                runOnUiThread(() -> alerts(id, enable, true));
                                break;
                            case "notificationSettings":
                                runOnUiThread(() -> {
                                    try {
                                        startActivity(new Intent(android.provider.Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                                            .putExtra(android.provider.Settings.EXTRA_APP_PACKAGE, getPackageName()));
                                        reply(id, "{}");
                                    } catch (RuntimeException e) { reply(id, "{\"error\":\"请在系统设置中允许通知\"}"); }
                                });
                                break;
                            case "vpnRecovery":
                                try {
                                    Recovery.setEnabled(app, request.getBoolean("enabled"));
                                    reply(id, ProxyVpn.state(app));
                                } catch (java.io.IOException unavailable) {
                                    reply(id, "{\"error\":\"请先断开 VPN 再修改自动恢复\"}");
                                }
                                break;
                            case "start":
                                if (BuildPolicy.STORE) {
                                    String check = Mobile.call("{\"action\":\"vpnCheck\"}");
                                    if (!new JSONObject(check).optBoolean("ok")) { reply(id, check); break; }
                                }
                                runOnUiThread(() -> prepareVpn(id));
                                break;
                            case "stop": runOnUiThread(() -> service(id, false)); break;
                            case "openConfigFile": runOnUiThread(() -> chooseFile(id, false)); break;
                            case "pickQR": runOnUiThread(() -> chooseFile(id, true)); break;
                            case "scanQR": runOnUiThread(() -> requestScan(id)); break;
                            case "vpnSettings":
                                runOnUiThread(() -> {
                                    try {
                                        startActivity(new Intent(android.provider.Settings.ACTION_VPN_SETTINGS));
                                        reply(id, "{}");
                                    } catch (RuntimeException unavailable) {
                                        reply(id, "{\"error\":\"请手动打开系统设置中的 VPN 页面\"}");
                                    }
                                });
                                break;
                            case "scopeInfo": reply(id, AppScope.summary(MainActivity.this)); break;
                            case "listApps": reply(id, AppScope.list(MainActivity.this)); break;
                            case "saveApps":
                                if (new JSONObject(Mobile.call(ProxyVpn.STATE)).getBoolean("running")) {
                                    reply(id, "{\"error\":\"请先断开 VPN 再修改分应用代理\"}");
                                } else reply(id, AppScope.save(MainActivity.this,request));
                                break;
                            case "exportUsage":
                            case "backup":
                                String result = Mobile.call(body);
                                JSONObject file = new JSONObject(result);
                                if (!file.has("data")) { reply(id,result); break; }
                                String encrypted = file.getString("data");
                                runOnUiThread(() -> chooseBackup(id, encrypted));
                                break;
                            case "pickBackup": runOnUiThread(() -> chooseBackup(id, null)); break;
                            case "clearBackup": imported = null; reply(id, "{}"); break;
                            case "previewBackup":
                            case "restore":
                                if (!request.optString("archive").isEmpty()) { reply(id,Mobile.call(body)); break; }
                                if (imported == null) { reply(id, "{\"error\":\"请先选择备份文件\"}"); break; }
                                reply(id, Mobile.call(request.put("value",imported).toString()));
                                break;
                            default: reply(id, Mobile.call(body));
                        }
                    } catch (Exception e) { reply(id, "{\"error\":\"操作失败\"}"); }
                });
            } catch (java.util.concurrent.RejectedExecutionException closed) { /* Activity closed. */ }
        }
    }

    private void chooseUpdate(int id) {
        if (choosing != 0) { reply(id, "{\"error\":\"请先完成文件选择\"}"); return; }
        choosing = id;
        try {
            startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT)
                .addCategory(Intent.CATEGORY_OPENABLE)
                .setType("application/vnd.android.package-archive").putExtra(Intent.EXTRA_TITLE,"Luma.apk"), SAVE_APK);
        } catch (RuntimeException e) {
            choosing = 0;
            reply(id, "{\"error\":\"无法保存安装包\"}");
        }
    }

    private void chooseBackup(int id, String encrypted) {
        if (choosing != 0) { reply(id, "{\"error\":\"请先完成文件选择\"}"); return; }
        choosing = id;
        exporting = encrypted;
        imported = null;
        boolean save = encrypted != null;
        boolean csv = save && encrypted.startsWith("date,upload_bytes,");
        Intent intent = new Intent(save ? Intent.ACTION_CREATE_DOCUMENT : Intent.ACTION_OPEN_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE).setType(csv ? "text/csv" : save ? "application/octet-stream" : "*/*");
        if (save) intent.putExtra(Intent.EXTRA_TITLE,"Luma-" + System.currentTimeMillis() + (csv ? ".csv" : ".luma"));
        try { startActivityForResult(intent, save ? EXPORT : IMPORT); }
        catch (RuntimeException unavailable) {
            choosing = 0;
            exporting = null;
            reply(id, "{\"error\":\"无法打开系统文件选择器\"}");
        }
    }

    private void transferBackup(int id, Uri uri, String encrypted) {
        try {
            if (!"content".equals(uri.getScheme())) throw new IllegalArgumentException();
            if (encrypted != null) {
                try (OutputStream out = getContentResolver().openOutputStream(uri, "wt")) {
                    out.write(encrypted.getBytes(StandardCharsets.US_ASCII));
                }
            } else {
                try (InputStream in = getContentResolver().openInputStream(uri)) {
                    ByteArrayOutputStream out = new ByteArrayOutputStream();
                    byte[] buf = new byte[8192];
                    int n;
                    while ((n = in.read(buf)) != -1) {
                        if (out.size() + n > (11 << 20)) throw new IllegalArgumentException();
                        out.write(buf,0,n);
                    }
                    imported = out.toString("US-ASCII");
                }
            }
            reply(id, "{\"ok\":true}");
        } catch (Exception e) { reply(id, "{\"error\":\"无法读写备份文件，请检查权限和文件大小\"}"); }
    }

    private void requestScan(int id) {
        if (!resumed || scanRequest != 0 || choosing != 0 || waiting != 0 ||
                web == null || !Privacy.accepted(this)) { reply(id, "{}"); return; }
        scanRequest = id;
        ui.postDelayed(scanTimeout, 75000);
        try {
            if (checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED)
                openScanner();
            else requestPermissions(new String[]{Manifest.permission.CAMERA}, SCAN);
        } catch (RuntimeException e) { finishScan(QrCamera.UNAVAILABLE); }
    }

    private void openScanner() {
        if (!resumed || scanRequest == 0 || scanner != null) return;
        if (web == null || !Privacy.accepted(this) || isFinishing()) { finishScan("{}"); return; }
        try {
            scanner = new QrCamera(this, web, this::finishScan);
            scanner.show();
        } catch (RuntimeException e) { finishScan(QrCamera.UNAVAILABLE); }
    }

    private void finishScan(String response) {
        if (scanRequest == 0) return;
        ui.removeCallbacks(scanTimeout);
        int id = scanRequest;
        scanRequest = 0;
        if (scanner != null) { scanner.close(); scanner = null; }
        if (response != null) reply(id, response);
    }

    private void chooseFile(int id, boolean qr) {
        if (choosing != 0) { reply(id, "{\"error\":\"请先完成文件选择\"}"); return; }
        choosing = id;
        try {
            startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT)
                .addCategory(Intent.CATEGORY_OPENABLE).setType(qr ? "image/*" : "*/*"), qr ? QR : FILE);
        } catch (RuntimeException unavailable) {
            choosing = 0;
            reply(id, "{\"error\":\"设备未提供文件选择器，请粘贴 YAML 内容\"}");
        }
    }

    // Read only the user-selected document, never a location supplied by JS.
    private void readFile(int id, Uri uri, boolean qr) {
        if (!"content".equals(uri.getScheme())) { reply(id, "{\"error\":\"不支持的文件来源\"}"); return; }
        try (InputStream in = getContentResolver().openInputStream(uri)) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buf = new byte[8192];
            int n;
            while ((n = in.read(buf)) != -1) {
                if (out.size() + n > 2097152) { reply(id, "{\"error\":\"文件超过 2 MiB\"}"); return; }
                out.write(buf, 0, n);
            }
            if (qr) {
                String mime = getContentResolver().getType(uri);
                if (mime == null || !mime.matches("image/(png|jpeg|gif|webp)")) {
                    reply(id, "{\"error\":\"请选择 PNG、JPEG、GIF 或 WebP 图片\"}");
                    return;
                }
                String data = android.util.Base64.encodeToString(out.toByteArray(), android.util.Base64.NO_WRAP);
                reply(id, new JSONObject().put("image", "data:" + mime + ";base64," + data).toString());
                return;
            }
            if (out.size() == 0) { reply(id, "{\"error\":\"导入内容为空\"}"); return; }
            String text = StandardCharsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(out.toByteArray())).toString();
            if (text.indexOf(0) >= 0) throw new CharacterCodingException();
            reply(id, new JSONObject().put("yaml", text).toString());
        } catch (CharacterCodingException e) {
            reply(id, "{\"error\":\"文件不可读，请选择 UTF-8 文本文件\"}");
        } catch (Exception e) { reply(id, "{\"error\":\"读取文件失败，请重新选择\"}"); }
    }

    private void prepareVpn(int id) {
        if (web == null || isDestroyed() || isFinishing() || !Privacy.accepted(this)) return;
        if (waiting != 0) { reply(id, "{\"error\":\"正在等待系统授权\"}"); return; }
        waiting = id;
        try {
            if (Build.VERSION.SDK_INT >= 33 &&
                    checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED &&
                    !getPreferences(MODE_PRIVATE).getBoolean("askedNotifications", false)) {
                getPreferences(MODE_PRIVATE).edit().putBoolean("askedNotifications", true).apply();
                requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, NOTIFICATIONS);
                return;
            }
            Intent permission = VpnService.prepare(this);
            if (permission == null) { waiting = 0; service(id, true); }
            else startActivityForResult(permission, VPN);
        } catch (RuntimeException e) {
            waiting = 0;
            reply(id, "{\"error\":\"无法申请 VPN 授权，请检查系统限制\"}");
        }
    }

    private void alerts(int id, boolean enabled, boolean request) {
        try {
            if (!Privacy.accepted(this) || isDestroyed() || isFinishing()) throw new SecurityException();
            if (enabled && request && Build.VERSION.SDK_INT >= 33 &&
                    checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                if (waiting != 0 || alertPermission != 0) throw new IllegalStateException();
                alertPermission = id;
                getPreferences(MODE_PRIVATE).edit().putBoolean("askedNotifications", true).apply();
                requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, ALERTS);
                return;
            }
            reply(id, SubscriptionUpdates.setEnabled(this, enabled));
        } catch (Exception denied) {
            if (alertPermission == id) alertPermission = 0;
            reply(id, "{\"error\":\"请在系统设置中允许通知\"}");
        }
    }

    @Override public void onRequestPermissionsResult(int code, String[] permissions, int[] results) {
        super.onRequestPermissionsResult(code, permissions, results);
        if (code == SCAN && scanRequest != 0) {
            if (results.length == 0 || results[0] != PackageManager.PERMISSION_GRANTED)
                finishScan("{\"error\":\"未获得相机权限，可改用选图\"}");
            else openScanner();
        } else if (code == ALERTS && alertPermission != 0) {
            int id = alertPermission;
            alertPermission = 0;
            alerts(id, true, false);
        } else if (code == NOTIFICATIONS && waiting != 0) {
            int id = waiting;
            waiting = 0;
            prepareVpn(id); // Notifications are optional. VPN consent is separate.
        }
    }

    private void service(final int id, boolean start) {
        Intent intent = new Intent(this, ProxyVpn.class).setAction(start ? ProxyVpn.START : ProxyVpn.STOP);
        intent.putExtra(ProxyVpn.REPLY, new ResultReceiver(new Handler(Looper.getMainLooper())) {
            @Override protected void onReceiveResult(int code, Bundle result) {
                reply(id, result.getString(ProxyVpn.REPLY));
            }
        });
        try {
            if (start) startForegroundService(intent);
            else startService(intent);
        } catch (RuntimeException e) {
            reply(id, "{\"error\":\"系统拒绝操作，请返回前台重试\"}");
        }
    }

    @Override protected void onActivityResult(int code, int result, Intent data) {
        super.onActivityResult(code, result, data);
        if (code == VPN && waiting != 0) {
            ProxyVpn.invalidateAuthorization();
            int id = waiting;
            waiting = 0;
            if (result == RESULT_OK) service(id, true);
            else reply(id, "{\"error\":\"未获得 VPN 授权\"}");
        } else if (code == SAVE_APK && choosing != 0 && BuildPolicy.COMMUNITY) {
            int id = choosing;
            choosing = 0;
            if (result != RESULT_OK || data == null || data.getData() == null) { reply(id, "{\"cancelled\":true}"); return; }
            updates.execute(() -> reply(id, update.save(this, data.getData())));
        } else if ((code == EXPORT || code == IMPORT) && choosing != 0) {
            int id = choosing;
            choosing = 0;
            String encrypted = exporting;
            exporting = null;
            if (result == RESULT_OK && data != null && data.getData() != null)
                worker.execute(() -> transferBackup(id, data.getData(), encrypted));
            else reply(id, "{\"cancelled\":true}");
        } else if ((code == FILE || code == QR) && choosing != 0) {
            int id = choosing;
            choosing = 0;
            if (result == RESULT_OK && data != null && data.getData() != null)
                worker.execute(() -> readFile(id, data.getData(), code == QR));
            else reply(id, "{}");
        }
    }

    @Override public void onTrimMemory(int level) {
        super.onTrimMemory(level);
        if (Privacy.accepted(this) && RecoveryPolicy.memoryPressure(level)) Mobile.trimMemory();
    }

    @Override public void onDestroy() {
        discardPanel();
        updates.shutdown();
        worker.shutdown();
        super.onDestroy();
    }
}
