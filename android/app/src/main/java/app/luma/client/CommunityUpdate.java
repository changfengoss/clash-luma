package app.luma.client;

import android.content.Context;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.net.Uri;
import java.io.File;
import java.io.InputStream;
import java.io.FileInputStream;
import java.io.OutputStream;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.Locale;
import org.json.JSONObject;
import mobile.Mobile;

// Direct installs only. Play builds have no update channel or install permission.
final class CommunityUpdate {
    private File staged;
    private String sha;
    static boolean handles(String op) {
        switch (op) {
            case "autoCheck": case "autoEnable": case "autoDisable": case "checkUpdate":
            case "downloadUpdate": case "updateInfo": case "saveUpdate": return true;
            default: return false;
        }
    }

    String execute(Context app, String op, String body) {
        if (!op.equals("downloadUpdate")) return Mobile.call(body);
        if (staged != null) staged.delete();
        staged = null;
        String raw = Mobile.call(body);
        try {
            JSONObject result = new JSONObject(raw);
            if (result.has("error")) return raw;
            String version = result.getString("version");
            File file = new File(result.getString("path"));
            File dir = new File(app.getFilesDir(), "updates");
            if (!dir.equals(file.getParentFile()) || !file.equals(file.getCanonicalFile()) ||
                    !file.getName().equals("Luma-" + version + "-Android-universal.apk")) throw new SecurityException();
            PackageManager pm = app.getPackageManager();
            PackageInfo installed = pm.getPackageInfo(app.getPackageName(), PackageManager.GET_SIGNATURES);
            PackageInfo next = pm.getPackageArchiveInfo(file.getPath(), PackageManager.GET_SIGNATURES);
            if (next == null || !installed.packageName.equals(next.packageName) ||
                    !version.equals(next.versionName) || next.versionCode <= installed.versionCode ||
                    installed.signatures == null || installed.signatures.length != 1 ||
                    !Arrays.equals(installed.signatures, next.signatures)) {
                file.delete();
                throw new SecurityException();
            }
            sha = result.getString("digest");
            staged = file;
            return "{\"verified\":true}";
        } catch (Exception e) { return "{\"error\":\"安装包版本或签名与当前应用不匹配\"}"; }
    }

    // Export only the verified app, never a WebView-supplied path.
    String save(Context app, Uri destination) {
        if (staged == null || !Privacy.accepted(app) || !"content".equals(destination.getScheme()))
            return "{\"error\":\"请重新下载并验证安装包\"}";
        try {
            MessageDigest hash = MessageDigest.getInstance("SHA-256");
            try (InputStream in = new FileInputStream(staged);
                 OutputStream out = app.getContentResolver().openOutputStream(destination, "wt")) {
                byte[] buffer = new byte[65536];
                int n;
                while ((n = in.read(buffer)) != -1) {
                    hash.update(buffer, 0, n);
                    out.write(buffer, 0, n);
                }
            }
            StringBuilder hex = new StringBuilder();
            for (byte b : hash.digest()) hex.append(String.format(Locale.ROOT,"%02x", b & 255));
            if (!sha.equals(hex.toString())) {
                app.getContentResolver().delete(destination,null,null);
                return "{\"error\":\"请重新下载并验证安装包\"}";
            }
            staged.delete();
            staged = null;
            return "{\"saved\":true}";
        } catch (Exception e) { return "{\"error\":\"无法保存安装包\"}"; }
    }
}
