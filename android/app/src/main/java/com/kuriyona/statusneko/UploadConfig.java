package com.kuriyona.statusneko;

import android.content.Context;
import android.content.SharedPreferences;

/** Persists upload settings and the last result. */
public final class UploadConfig {

    private static final String PREFS = "upload";
    private static final String KEY_ENABLED = "enabled";
    private static final String KEY_URL = "url";
    private static final String KEY_TOKEN = "token";
    private static final String KEY_CUSTOM_NAME = "customName";
    private static final String KEY_LAST_SUCCESS = "lastSuccessAt";
    private static final String KEY_LAST_ERROR = "lastError";

    private UploadConfig() {
    }

    private static SharedPreferences prefs(Context context) {
        return context.getApplicationContext()
                .getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static boolean isEnabled(Context context) {
        return prefs(context).getBoolean(KEY_ENABLED, false);
    }

    public static String url(Context context) {
        return prefs(context).getString(KEY_URL, "");
    }

    public static String token(Context context) {
        return prefs(context).getString(KEY_TOKEN, "");
    }

    public static String customName(Context context) {
        return prefs(context).getString(KEY_CUSTOM_NAME, "");
    }

    public static long lastSuccessAt(Context context) {
        return prefs(context).getLong(KEY_LAST_SUCCESS, 0);
    }

    public static String lastError(Context context) {
        return prefs(context).getString(KEY_LAST_ERROR, "");
    }

    public static void save(Context context, boolean enabled, String url,
                            String token, String customName) {
        prefs(context).edit()
                .putBoolean(KEY_ENABLED, enabled)
                .putString(KEY_URL, url.trim())
                .putString(KEY_TOKEN, token.trim())
                .putString(KEY_CUSTOM_NAME, customName.trim())
                .apply();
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
