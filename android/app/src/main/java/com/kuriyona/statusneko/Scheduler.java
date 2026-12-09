package com.kuriyona.statusneko;

import android.content.Context;
import android.content.SharedPreferences;

import androidx.work.BackoffPolicy;
import androidx.work.Constraints;
import androidx.work.ExistingPeriodicWorkPolicy;
import androidx.work.ExistingWorkPolicy;
import androidx.work.NetworkType;
import androidx.work.OneTimeWorkRequest;
import androidx.work.PeriodicWorkRequest;
import androidx.work.WorkManager;

import java.util.concurrent.TimeUnit;

/** Owns the 15-minute periodic WorkManager jobs and their persisted toggle state. */
public final class Scheduler {

    private static final String PREFS = "schedule";
    private static final String KEY_ENABLED = "periodic_enabled";
    private static final String UNIQUE_WORK = "status_record";
    private static final String UNIQUE_UPLOAD = "status_upload_periodic";
    private static final String UNIQUE_UPLOAD_ONCE = "status_upload_once";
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

    /** Starts or stops the periodic upload job. */
    public static void setUploadEnabled(Context context, boolean enabled) {
        Context app = context.getApplicationContext();
        WorkManager workManager = WorkManager.getInstance(app);
        if (enabled) {
            PeriodicWorkRequest request = new PeriodicWorkRequest.Builder(
                    UploadWorker.class, INTERVAL_MINUTES, TimeUnit.MINUTES)
                    .setConstraints(networkConstraints())
                    .build();
            workManager.enqueueUniquePeriodicWork(
                    UNIQUE_UPLOAD, ExistingPeriodicWorkPolicy.UPDATE, request);
        } else {
            workManager.cancelUniqueWork(UNIQUE_UPLOAD);
            workManager.cancelUniqueWork(UNIQUE_UPLOAD_ONCE);
        }
    }

    /** Queues one upload now, replacing a pending one. */
    public static void enqueueUpload(Context context) {
        Context app = context.getApplicationContext();
        OneTimeWorkRequest request = new OneTimeWorkRequest.Builder(UploadWorker.class)
                .setConstraints(networkConstraints())
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
                .build();
        WorkManager.getInstance(app).enqueueUniqueWork(
                UNIQUE_UPLOAD_ONCE, ExistingWorkPolicy.REPLACE, request);
    }

    private static Constraints networkConstraints() {
        return new Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build();
    }
}
