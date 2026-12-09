package com.kuriyona.statusneko;

import android.content.Context;
import android.content.SharedPreferences;

import androidx.work.ExistingPeriodicWorkPolicy;
import androidx.work.PeriodicWorkRequest;
import androidx.work.WorkManager;

import java.util.concurrent.TimeUnit;

/** Owns the 15-minute periodic WorkManager job and its persisted toggle state. */
public final class Scheduler {

    private static final String PREFS = "schedule";
    private static final String KEY_ENABLED = "periodic_enabled";
    private static final String UNIQUE_WORK = "status_record";
    private static final long INTERVAL_MINUTES = 15;

    private Scheduler() {
    }

    private static SharedPreferences prefs(Context context) {
        return context.getApplicationContext()
                .getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static void setEnabled(Context context, boolean enabled) {
        Context app = context.getApplicationContext();
        WorkManager workManager = WorkManager.getInstance(app);
        if (enabled) {
            PeriodicWorkRequest request = new PeriodicWorkRequest.Builder(
                    LogWorker.class, INTERVAL_MINUTES, TimeUnit.MINUTES)
                    .build();
            workManager.enqueueUniquePeriodicWork(
                    UNIQUE_WORK, ExistingPeriodicWorkPolicy.UPDATE, request);
        } else {
            workManager.cancelUniqueWork(UNIQUE_WORK);
        }
        prefs(app).edit().putBoolean(KEY_ENABLED, enabled).apply();
    }

    public static boolean isEnabled(Context context) {
        return prefs(context).getBoolean(KEY_ENABLED, false);
    }
}
