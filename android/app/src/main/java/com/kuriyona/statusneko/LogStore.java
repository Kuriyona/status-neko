package com.kuriyona.statusneko;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.List;
import java.util.Locale;

/** Persists fetch records so they survive app restarts. */
public final class LogStore {

    private static final String PREFS = "fetch_logs";
    private static final String KEY_LOGS = "logs";
    private static final int MAX_ENTRIES = 200;

    private LogStore() {
    }

    public static final class Entry {
        public final long time;
        public final int batteryPercent;
        public final boolean charging;
        public final String network;

        public Entry(long time, int batteryPercent, boolean charging, String network) {
            this.time = time;
            this.batteryPercent = batteryPercent;
            this.charging = charging;
            this.network = network;
        }

        JSONObject toJson() throws JSONException {
            JSONObject o = new JSONObject();
            o.put("time", time);
            o.put("battery", batteryPercent);
            o.put("charging", charging);
            o.put("network", network);
            return o;
        }

        static Entry fromJson(JSONObject o) {
            return new Entry(
                    o.optLong("time"),
                    o.optInt("battery", -1),
                    o.optBoolean("charging"),
                    o.optString("network", "未知"));
        }

        public String format() {
            String when = new SimpleDateFormat("MM-dd HH:mm", Locale.getDefault())
                    .format(new Date(time));
            String power = batteryPercent >= 0
                    ? batteryPercent + "%" + (charging ? " · 充电中" : "")
                    : "电量未知";
            return when + "    电量 " + power + "    ·    " + network;
        }
    }

    private static SharedPreferences prefs(Context context) {
        return context.getApplicationContext()
                .getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static synchronized void append(Context context, Entry entry) {
        List<Entry> entries = all(context);
        entries.add(0, entry);
        while (entries.size() > MAX_ENTRIES) {
            entries.remove(entries.size() - 1);
        }
        JSONArray array = new JSONArray();
        for (Entry e : entries) {
            try {
                array.put(e.toJson());
            } catch (JSONException ignored) {
                // skip malformed entry
            }
        }
        prefs(context).edit().putString(KEY_LOGS, array.toString()).apply();
    }

    /** Newest entry first. */
    public static synchronized List<Entry> all(Context context) {
        List<Entry> entries = new ArrayList<>();
        String raw = prefs(context).getString(KEY_LOGS, "[]");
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

    public static synchronized void clear(Context context) {
        prefs(context).edit().remove(KEY_LOGS).apply();
    }
}
