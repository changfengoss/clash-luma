package app.luma.client;

import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.net.VpnService;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

// App visibility is limited to launcher activities. Package names stay on this device.
final class AppScope {
    private static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences("vpn-scope", Context.MODE_PRIVATE);
    }

    private static Map<String,String> apps(Context c) {
        PackageManager pm = c.getPackageManager();
        Intent query = new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER);
        Map<String,String> names = new TreeMap<>();
        for (ResolveInfo info : pm.queryIntentActivities(query, 0)) {
            String pkg = info.activityInfo.packageName;
            if (!pkg.equals(c.getPackageName()) && info.activityInfo.applicationInfo.uid != c.getApplicationInfo().uid) {
                names.put(pkg, info.activityInfo.applicationInfo.loadLabel(pm).toString());
            }
        }
        return names;
    }

    static synchronized String summary(Context c) throws JSONException {
        SharedPreferences p = prefs(c);
        return new JSONObject().put("mode",p.getString("mode","all"))
            .put("count",p.getStringSet("selected",new HashSet<>()).size()).toString();
    }

    static String list(Context c) throws JSONException {
        SharedPreferences p = prefs(c);
        Set<String> selected = p.getStringSet("selected", new HashSet<>());
        Map<String,String> names = apps(c);
        JSONArray rows = new JSONArray();
        for (String pkg : selected) if (!names.containsKey(pkg)) names.put(pkg, pkg + (Privacy.english(c) ? " (unavailable)" : "（不可用）"));
        for (Map.Entry<String,String> app : names.entrySet()) {
            rows.put(new JSONObject().put("pkg", app.getKey()).put("name", app.getValue())
                .put("selected", selected.contains(app.getKey())));
        }
        return new JSONObject().put("mode", p.getString("mode","all")).put("apps",rows).toString();
    }

    static synchronized String save(Context c, JSONObject request) throws JSONException {
        String mode = request.getString("mode");
        if (!"allow".equals(mode) && !"exclude".equals(mode) && !"all".equals(mode))
            return "{\"error\":\"请选择有效的分应用模式\"}";
        Set<String> selected = new HashSet<>();
        JSONArray rows = request.getJSONArray("selected");
        Map<String,String> visible = apps(c);
        for (int i = 0; i < rows.length(); i++) {
            String pkg = rows.getString(i);
            if (!visible.containsKey(pkg))
                return "{\"error\":\"应用已变化，请取消选择不可用的应用\"}";
            selected.add(pkg);
        }
        if (!"all".equals(mode) && selected.isEmpty()) return "{\"error\":\"请至少选择一个应用\"}";
        if (!prefs(c).edit().putString("mode",mode).putStringSet("selected",selected).commit())
            return "{\"error\":\"无法保存应用列表\"}";
        return "{}";
    }

    static synchronized void apply(Context c,VpnService.Builder builder) throws PackageManager.NameNotFoundException {
        SharedPreferences p = prefs(c);
        String mode = p.getString("mode","all");
        Set<String> selected = p.getStringSet("selected", new HashSet<>());
        if ("allow".equals(mode)) {
            // An empty allowlist would cause Android to route all applications.
            if (selected.isEmpty()) throw new PackageManager.NameNotFoundException();
            for (String pkg : selected) {
                if (c.getPackageManager().getApplicationInfo(pkg,0).uid == c.getApplicationInfo().uid)
                    throw new PackageManager.NameNotFoundException();
                builder.addAllowedApplication(pkg);
            }
            return;
        }
        if (!"all".equals(mode) && !"exclude".equals(mode)) throw new PackageManager.NameNotFoundException();
        builder.addDisallowedApplication(c.getPackageName());
        if ("exclude".equals(mode)) {
            for (String pkg : selected) builder.addDisallowedApplication(pkg);
        }
    }
}
