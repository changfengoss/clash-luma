package app.luma.client;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.io.IOException;
import java.security.KeyStore;
import java.security.SecureRandom;
import java.util.Arrays;
import java.util.Locale;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;
import mobile.Mobile;
import org.json.JSONObject;

final class Privacy {
    private static final int REVISION = 3;
    private static final String ALIAS = "luma.profile.v1";
    private static boolean ready;
    private static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences("local-privacy", Context.MODE_PRIVATE);
    }
    static boolean accepted(Context c) {
        return prefs(c).getInt("consent", 0) == REVISION;
    }
    static boolean english(Context c) {
        return "en".equals(prefs(c).getString("language", Locale.getDefault().getLanguage().equals("zh") ? "zh" : "en"));
    }
    static String status(Context c) throws Exception {
        return new JSONObject().put("accepted", accepted(c)).put("revision", REVISION)
            .put("store", BuildPolicy.STORE).put("language", english(c) ? "en" : "zh").toString();
    }
    static synchronized String language(Context c, String language) throws Exception {
        if (!("en".equals(language) || "zh".equals(language)) ||
                !prefs(c).edit().putString("language", language).commit()) throw new IOException();
        return status(c);
    }

    static synchronized String update(Context c, boolean grant, int revision) throws Exception {
        if (revision != REVISION) throw new IOException();
        if (!grant && (ProxyVpn.active() || ProxyVpn.starting())) {
            return "{\"error\":\"请先断开 VPN 再撤回同意\"}";
        }
        if (!prefs(c).edit().putInt("consent", grant ? REVISION : 0).commit()) throw new IOException();
        if (!grant) {
            Recovery.disarm(c);
            if (ready) {
                Mobile.call("{\"action\":\"autoArchive\",\"enabled\":false}");
                SubscriptionUpdates.stop(c);
            }
            ready = false;
        }
        return status(c);
    }

    static synchronized void configure(Context c) throws Exception {
        if (!accepted(c)) throw new SecurityException();
        if (ready) return;
        byte[] dataKey = getKey(c);
        try {
            Mobile.configureSecure(c.getFilesDir().getAbsolutePath(), dataKey, BuildPolicy.STORE);
            if (android.os.Build.VERSION.SDK_INT >= 29) {
                Context app = c.getApplicationContext();
                Mobile.setAppOwner((protocol, src, sp, dst, dp) -> {
                    try {
                        java.net.InetSocketAddress local = new java.net.InetSocketAddress(android.net.InetAddresses.parseNumericAddress(src), (int)sp);
                        java.net.InetSocketAddress remote = new java.net.InetSocketAddress(android.net.InetAddresses.parseNumericAddress(dst), (int)dp);
                        int uid = app.getSystemService(android.net.ConnectivityManager.class)
                            .getConnectionOwnerUid((int)protocol, local, remote);
                        if (uid < 0) return "";
                        String[] names = app.getPackageManager().getPackagesForUid(uid);
                        return names != null && names.length == 1 ? names[0] : "UID " + uid;
                    } catch (RuntimeException unavailable) { return ""; }
                });
            }
            SubscriptionUpdates.start(c);
            ready = true;
        } finally { Arrays.fill(dataKey, (byte) 0); }
    }

    // The Android Keystore key is non-exportable. Only a wrapped, random data
    // key is persisted. Never silently create a replacement for a missing key.
    private static byte[] getKey(Context c) throws Exception {
        KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
        ks.load(null);
        String saved = prefs(c).getString("wrapped", null);
        SecretKey master = (SecretKey) ks.getKey(ALIAS, null);
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        if (saved != null) {
            byte[] record = Base64.decode(saved, Base64.NO_WRAP);
            if (master == null || record.length != 60) throw new IOException();
            cipher.init(Cipher.DECRYPT_MODE, master, new GCMParameterSpec(128, record, 0, 12));
            return cipher.doFinal(record, 12, record.length - 12);
        }
        if (master == null) {
            KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
            generator.init(new KeyGenParameterSpec.Builder(ALIAS,
                KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setKeySize(256).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
            master = generator.generateKey();
        }
        byte[] data = new byte[32];
        new SecureRandom().nextBytes(data);
        cipher.init(Cipher.ENCRYPT_MODE, master);
        byte[] encrypted = cipher.doFinal(data);
        if (cipher.getIV().length != 12 || encrypted.length != 48) throw new IOException();
        byte[] record = Arrays.copyOf(cipher.getIV(), 60);
        System.arraycopy(encrypted, 0, record, 12, encrypted.length);
        if (!prefs(c).edit().putString("wrapped", Base64.encodeToString(record, Base64.NO_WRAP)).commit()) {
            Arrays.fill(data, (byte) 0);
            throw new IOException();
        }
        return data;
    }
}
