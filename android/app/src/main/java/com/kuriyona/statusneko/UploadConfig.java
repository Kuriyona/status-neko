package com.kuriyona.statusneko;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;

/** Persists upload settings and the last result. */
public final class UploadConfig {

    private static final String PREFS = "upload";
    private static final String KEY_ENABLED = "enabled";
    private static final String KEY_ENDPOINTS = "endpoints";
    private static final String KEY_CUSTOM_NAME = "customName";
    private static final String KEY_INTERVAL = "intervalMinutes";
    private static final String KEY_DEVICE_CLASS = "deviceClass";
    private static final String KEY_LAST_SUCCESS = "lastSuccessAt";
    private static final String KEY_LAST_ERROR = "lastError";
    // Written by earlier versions; read once and migrated on the next save.
    private static final String KEY_LEGACY_URL = "url";
    private static final String KEY_LEGACY_TOKEN = "token";

    public static final int DEFAULT_INTERVAL_MINUTES = 15;
    public static final int MIN_INTERVAL_MINUTES = 15;
    public static final int MAX_INTERVAL_MINUTES = 1440;

    private UploadConfig() {
    }

    /** One upload destination, its token and whether uploads go to it. */
    public static final class Endpoint {
        public String url;
        public String token;
        public boolean enabled;

        public Endpoint() {
            this("", "", true);
        }

        public Endpoint(String url, String token, boolean enabled) {
            this.url = url == null ? "" : url;
            this.token = token == null ? "" : token;
            this.enabled = enabled;
        }
    }

    private static SharedPreferences prefs(Context context) {
        return context.getApplicationContext()
                .getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    /** Whether periodic uploads run. Manual uploads are independent of it. */
    public static boolean isEnabled(Context context) {
        return prefs(context).getBoolean(KEY_ENABLED, false);
    }

    public static void setEnabled(Context context, boolean enabled) {
        prefs(context).edit().putBoolean(KEY_ENABLED, enabled).apply();
    }

    /** Returns the saved endpoints, migrating the old single address. */
    public static List<Endpoint> endpoints(Context context) {
        SharedPreferences prefs = prefs(context);
        List<Endpoint> list = new ArrayList<>();
        String raw = prefs.getString(KEY_ENDPOINTS, "");
        if (raw != null && !raw.isEmpty()) {
            try {
                JSONArray array = new JSONArray(raw);
                for (int i = 0; i < array.length(); i++) {
                    JSONObject item = array.optJSONObject(i);
                    if (item != null) {
                        list.add(new Endpoint(item.optString("url", ""),
                                item.optString("token", ""),
                                item.optBoolean("enabled", true)));
                    }
                }
            } catch (JSONException ignored) {
                // 损坏的列表按未配置处理
            }
        }
        if (list.isEmpty()) {
            String url = prefs.getString(KEY_LEGACY_URL, "");
            String token = prefs.getString(KEY_LEGACY_TOKEN, "");
            if ((url != null && !url.isEmpty()) || (token != null && !token.isEmpty())) {
                list.add(new Endpoint(url, token, true));
            }
        }
        if (list.isEmpty()) {
            list.add(new Endpoint());
        }
        return list;
    }

    /** Returns the endpoints uploads are sent to. */
    public static List<Endpoint> enabledEndpoints(Context context) {
        List<Endpoint> out = new ArrayList<>();
        for (Endpoint endpoint : endpoints(context)) {
            if (endpoint.enabled && !endpoint.url.trim().isEmpty()) {
                out.add(endpoint);
            }
        }
        return out;
    }

    public static void saveEndpoints(Context context, List<Endpoint> endpoints) {
        JSONArray array = new JSONArray();
        for (Endpoint endpoint : endpoints) {
            JSONObject item = new JSONObject();
            try {
                item.put("url", endpoint.url == null ? "" : endpoint.url.trim());
                item.put("token", endpoint.token == null ? "" : endpoint.token.trim());
                item.put("enabled", endpoint.enabled);
            } catch (JSONException ignored) {
                // put 只会在键为 null 时失败，这里不会发生
            }
            array.put(item);
        }
        prefs(context).edit()
                .putString(KEY_ENDPOINTS, array.toString())
                .remove(KEY_LEGACY_URL)
                .remove(KEY_LEGACY_TOKEN)
                .apply();
    }

    public static String customName(Context context) {
        return prefs(context).getString(KEY_CUSTOM_NAME, "");
    }

    public static void setCustomName(Context context, String name) {
        prefs(context).edit()
                .putString(KEY_CUSTOM_NAME, name == null ? "" : name.trim())
                .apply();
    }

    public static int intervalMinutes(Context context) {
        return clampInterval(prefs(context).getInt(KEY_INTERVAL, DEFAULT_INTERVAL_MINUTES));
    }

    /** auto / phone / tablet; auto uses WindowSizeClass. */
    public static String deviceClass(Context context) {
        String value = prefs(context).getString(KEY_DEVICE_CLASS, "auto");
        if ("phone".equals(value) || "tablet".equals(value)) {
            return value;
        }
        return "auto";
    }

    public static void setDeviceClass(Context context, String value) {
        String stored = "phone".equals(value) || "tablet".equals(value) ? value : "auto";
        prefs(context).edit().putString(KEY_DEVICE_CLASS, stored).apply();
    }

    public static void setIntervalMinutes(Context context, int minutes) {
        prefs(context).edit().putInt(KEY_INTERVAL, clampInterval(minutes)).apply();
    }

    public static int clampInterval(int minutes) {
        return Math.max(MIN_INTERVAL_MINUTES, Math.min(MAX_INTERVAL_MINUTES, minutes));
    }

    public static long lastSuccessAt(Context context) {
        return prefs(context).getLong(KEY_LAST_SUCCESS, 0);
    }

    public static String lastError(Context context) {
        return prefs(context).getString(KEY_LAST_ERROR, "");
    }

    public static void recordSuccess(Context context, long at) {
        prefs(context).edit()
                .putLong(KEY_LAST_SUCCESS, at)
                .remove(KEY_LAST_ERROR)
                .apply();
    }

    public static void recordError(Context context, String error) {
        String message = error == null ? "未知错误" : error;
        if (message.length() > 300) {
            message = message.substring(0, 300);
        }
        prefs(context).edit().putString(KEY_LAST_ERROR, message).apply();
    }
}
