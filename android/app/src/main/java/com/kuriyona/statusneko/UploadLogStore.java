package com.kuriyona.statusneko;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;

/** Upload attempts, retained for at most one day. */
public final class UploadLogStore {

    private static final String PREFS = "upload_logs";
    private static final String KEY_ENTRIES = "entries";
    private static final long RETENTION_MS = 24L * 60 * 60 * 1000;
    private static final int MAX_ENTRIES = 200;

    private UploadLogStore() {
    }

    public static final class Entry {
        public final long time;
        public final String trigger;
        public final String mode;
        public final String scope;
        public final boolean ok;
        public final String message;
        public final String body;

        public Entry(long time, String trigger, String mode, String scope,
                     boolean ok, String message, String body) {
            this.time = time;
            this.trigger = trigger;
            this.mode = mode;
            this.scope = scope;
            this.ok = ok;
            this.message = message == null ? "" : message;
            this.body = body;
        }

        JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("time", time);
            o.put("trigger", trigger);
            o.put("mode", mode);
            o.put("scope", scope);
            o.put("ok", ok);
            o.put("message", message);
            if (body != null) {
                o.put("body", body);
            }
            return o;
        }

        static Entry fromJson(JSONObject o) {
            return new Entry(
                    o.optLong("time"),
                    o.optString("trigger", "manual"),
                    o.optString("mode", "merge"),
                    o.optString("scope", "incremental"),
                    o.optBoolean("ok", false),
                    o.optString("message", ""),
                    o.has("body") ? o.optString("body", "") : null);
        }

        public String triggerLabel() {
            return "auto".equals(trigger) ? "自动" : "手动";
        }

        public String scopeLabel() {
            if ("overwrite".equals(mode)) {
                return "覆盖";
            }
            return "sevenDays".equals(scope) ? "7天" : "增量";
        }
    }

    private static SharedPreferences prefs(Context context) {
        return context.getApplicationContext()
                .getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static synchronized void append(Context context, Entry entry) {
        List<Entry> entries = readAll(context);
        entries.add(0, entry);
        long cutoff = System.currentTimeMillis() - RETENTION_MS;
        while (!entries.isEmpty()
                && (entries.size() > MAX_ENTRIES || entries.get(entries.size() - 1).time < cutoff)) {
            entries.remove(entries.size() - 1);
        }
        write(context, entries);
    }

    /** Newest first; entries older than one day are dropped. */
    public static synchronized List<Entry> all(Context context) {
        List<Entry> entries = readAll(context);
        long cutoff = System.currentTimeMillis() - RETENTION_MS;
        int before = entries.size();
        entries.removeIf(entry -> entry.time < cutoff);
        if (entries.size() != before) {
            write(context, entries);
        }
        return entries;
    }

    public static synchronized void clear(Context context) {
        prefs(context).edit().remove(KEY_ENTRIES).apply();
    }

    private static List<Entry> readAll(Context context) {
        List<Entry> entries = new ArrayList<>();
        String raw = prefs(context).getString(KEY_ENTRIES, "[]");
        try {
            JSONArray array = new JSONArray(raw);
            for (int i = 0; i < array.length(); i++) {
                JSONObject o = array.optJSONObject(i);
                if (o != null) {
                    entries.add(Entry.fromJson(o));
                }
            }
        } catch (JSONException ignored) {
            // corrupted store: start fresh
        }
        return entries;
    }

    private static void write(Context context, List<Entry> entries) {
        JSONArray array = new JSONArray();
        for (Entry entry : entries) {
            try {
                array.put(entry.toJson());
            } catch (JSONException ignored) {
                // skip malformed entry
            }
        }
        prefs(context).edit().putString(KEY_ENTRIES, array.toString()).apply();
    }
}
