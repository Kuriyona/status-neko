package com.kuriyona.statusneko;

import android.app.AppOpsManager;
import android.app.NotificationManager;
import android.app.usage.UsageEvents;
import android.app.usage.UsageStatsManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.graphics.Rect;
import android.media.AudioManager;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Process;
import android.util.DisplayMetrics;
import android.view.WindowManager;

import androidx.window.core.layout.WindowSizeClass;

import java.util.ArrayList;
import java.util.Calendar;
import java.util.List;

/** Reads battery, network, ringer / DND state and per-day screen-on time. */
public final class Recorder {

    private Recorder() {
    }

    public static final class Status {
        public final int batteryPercent;
        public final boolean charging;
        public final String network;
        public final String ringMode;
        public final boolean doNotDisturb;

        Status(int batteryPercent, boolean charging, String network,
               String ringMode, boolean doNotDisturb) {
            this.batteryPercent = batteryPercent;
            this.charging = charging;
            this.network = network;
            this.ringMode = ringMode;
            this.doNotDisturb = doNotDisturb;
        }
    }

    public static Status read(Context context) {
        int[] battery = batteryStatus(context);
        return new Status(battery[0], battery[1] == 1, networkType(context),
                ringMode(context), doNotDisturb(context));
    }

    /** Tablet threshold: WindowSizeClass width Medium and above. */
    private static final int TABLET_MIN_WIDTH_DP = WindowSizeClass.WIDTH_DP_MEDIUM_LOWER_BOUND;

    /** Upload platform key: android-phone or android-tablet; user setting overrides detection. */
    public static String platform(Context context) {
        String override = UploadConfig.deviceClass(context);
        if ("phone".equals(override) || "tablet".equals(override)) {
            return "android-" + override;
        }
        return detectPlatform(context);
    }

    private static String detectPlatform(Context context) {
        DisplayMetrics metrics = context.getResources().getDisplayMetrics();
        float density = metrics.density > 0 ? metrics.density : 1f;
        float widthDp = 0f;
        float heightDp = 0f;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            try {
                WindowManager manager = context.getSystemService(WindowManager.class);
                if (manager != null) {
                    Rect bounds = manager.getMaximumWindowMetrics().getBounds();
                    widthDp = bounds.width() / density;
                    heightDp = bounds.height() / density;
                }
            } catch (RuntimeException ignored) {
                // fall back to display metrics
            }
        }
        if (widthDp <= 0f || heightDp <= 0f) {
            widthDp = metrics.widthPixels / density;
            heightDp = metrics.heightPixels / density;
        }
        WindowSizeClass sizeClass = new WindowSizeClass(widthDp, heightDp);
        return sizeClass.isWidthAtLeastBreakpoint(TABLET_MIN_WIDTH_DP)
                ? "android-tablet" : "android-phone";
    }

    /** @return {percent, charging ? 1 : 0} */
    public static int[] batteryStatus(Context context) {
        Intent intent = context.registerReceiver(
                null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        if (intent == null) {
            return new int[]{-1, 0};
        }
        int level = intent.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
        int scale = intent.getIntExtra(BatteryManager.EXTRA_SCALE, 100);
        int status = intent.getIntExtra(BatteryManager.EXTRA_STATUS, 0);
        boolean charging = status == BatteryManager.BATTERY_STATUS_CHARGING
                || status == BatteryManager.BATTERY_STATUS_FULL;
        int percent = level >= 0 && scale > 0 ? Math.round(level * 100f / scale) : -1;
        return new int[]{percent, charging ? 1 : 0};
    }

    /** Stable code for uploads; the UI maps it to a localized label. */
    public static String networkTypeCode(Context context) {
        ConnectivityManager manager = context.getSystemService(ConnectivityManager.class);
        if (manager == null) {
            return "other";
        }
        Network network = manager.getActiveNetwork();
        NetworkCapabilities caps = network == null
                ? null
                : manager.getNetworkCapabilities(network);
        if (caps == null) {
            return "none";
        }
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) {
            return "wifi";
        }
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) {
            return "cellular";
        }
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
            return "ethernet";
        }
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
            return "vpn";
        }
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_BLUETOOTH)) {
            return "bluetooth";
        }
        return "other";
    }

    public static String networkType(Context context) {
        return networkLabel(networkTypeCode(context));
    }

    public static String networkLabel(String code) {
        switch (code) {
            case "wifi":
                return "Wi-Fi";
            case "cellular":
                return "移动网络";
            case "ethernet":
                return "以太网";
            case "vpn":
                return "VPN";
            case "bluetooth":
                return "蓝牙网络";
            case "none":
                return "未连接";
            case "other":
                return "未知";
            default:
                return "未知";
        }
    }

    /** Stable code for uploads: ring / vibrate / silent. */
    public static String ringMode(Context context) {
        AudioManager manager = context.getSystemService(AudioManager.class);
        if (manager == null) {
            return "ring";
        }
        switch (manager.getRingerMode()) {
            case AudioManager.RINGER_MODE_SILENT:
                return "silent";
            case AudioManager.RINGER_MODE_VIBRATE:
                return "vibrate";
            default:
                return "ring";
        }
    }

    public static String ringModeLabel(String code) {
        switch (code) {
            case "silent":
                return "静音";
            case "vibrate":
                return "震动";
            default:
                return "响铃";
        }
    }

    public static boolean doNotDisturb(Context context) {
        NotificationManager manager = context.getSystemService(NotificationManager.class);
        if (manager == null) {
            return false;
        }
        return manager.getCurrentInterruptionFilter()
                != NotificationManager.INTERRUPTION_FILTER_ALL;
    }

    public static boolean hasUsageAccess(Context context) {
        AppOpsManager ops = context.getSystemService(AppOpsManager.class);
        if (ops == null) {
            return false;
        }
        int mode = ops.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS,
                Process.myUid(), context.getPackageName());
        return mode == AppOpsManager.MODE_ALLOWED;
    }

    public static final class DailyScreen {
        public final long dayStart;
        public final double minutes;

        DailyScreen(long dayStart, double minutes) {
            this.dayStart = dayStart;
            this.minutes = minutes;
        }
    }

    /** Oldest day first; the last entry is today. Empty when usage access is missing. */
    public static List<DailyScreen> weeklyScreenTime(Context context) {
        List<DailyScreen> result = new ArrayList<>();
        if (!hasUsageAccess(context)) {
            return result;
        }
        UsageStatsManager usm = context.getSystemService(UsageStatsManager.class);
        if (usm == null) {
            return result;
        }

        long[] starts = new long[7];
        Calendar cal = Calendar.getInstance();
        cal.set(Calendar.HOUR_OF_DAY, 0);
        cal.set(Calendar.MINUTE, 0);
        cal.set(Calendar.SECOND, 0);
        cal.set(Calendar.MILLISECOND, 0);
        for (int i = 6; i >= 0; i--) {
            starts[i] = cal.getTimeInMillis();
            cal.add(Calendar.DAY_OF_MONTH, -1);
        }

        long now = System.currentTimeMillis();
        for (int i = 0; i < 7; i++) {
            long start = starts[i];
            long end = i == 6 ? now : Math.min(starts[i + 1], now);
            double minutes = end > start ? onScreenMinutes(usm, start, end) : 0;
            result.add(new DailyScreen(start, minutes));
        }
        return result;
    }

    private static double onScreenMinutes(UsageStatsManager usm, long start, long end) {
        UsageEvents events = usm.queryEvents(start, end);
        if (events == null) {
            return 0;
        }
        UsageEvents.Event event = new UsageEvents.Event();
        long onSince = -1;
        long total = 0;
        while (events.hasNextEvent()) {
            events.getNextEvent(event);
            int type = event.getEventType();
            if (type == UsageEvents.Event.SCREEN_INTERACTIVE) {
                if (onSince < 0) {
                    onSince = event.getTimeStamp();
                }
            } else if (type == UsageEvents.Event.SCREEN_NON_INTERACTIVE) {
                if (onSince >= 0) {
                    total += Math.max(0, event.getTimeStamp() - onSince);
                    onSince = -1;
                }
            }
        }
        if (onSince >= 0) {
            total += Math.max(0, end - onSince);
        }
        return total / 60000.0;
    }
}
