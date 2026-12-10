package com.kuriyona.statusneko;

import android.content.Context;

import androidx.work.BackoffPolicy;
import androidx.work.Constraints;
import androidx.work.ExistingPeriodicWorkPolicy;
import androidx.work.NetworkType;
import androidx.work.PeriodicWorkRequest;
import androidx.work.WorkManager;

import java.util.concurrent.TimeUnit;

/** Owns the periodic upload job and its configurable interval. */
public final class Scheduler {

    private static final String UNIQUE_UPLOAD = "status_upload_periodic";
    // Jobs from the removed local-record feature; cancelled on app start.
    private static final String LEGACY_RECORD = "status_record";
    private static final String LEGACY_UPLOAD_ONCE = "status_upload_once";

    private Scheduler() {
    }

    /** Starts or stops periodic uploads using the configured interval. */
    public static void setUploadEnabled(Context context, boolean enabled) {
        Context app = context.getApplicationContext();
        WorkManager workManager = WorkManager.getInstance(app);
        if (enabled) {
            workManager.enqueueUniquePeriodicWork(
                    UNIQUE_UPLOAD, ExistingPeriodicWorkPolicy.UPDATE, request(app));
        } else {
            workManager.cancelUniqueWork(UNIQUE_UPLOAD);
        }
    }

    /** Re-applies the interval while keeping the job enabled. */
    public static void rescheduleUpload(Context context) {
        if (!UploadConfig.isEnabled(context)) {
            return;
        }
        Context app = context.getApplicationContext();
        WorkManager.getInstance(app).enqueueUniquePeriodicWork(
                UNIQUE_UPLOAD, ExistingPeriodicWorkPolicy.UPDATE, request(app));
    }

    public static void cancelLegacyWork(Context context) {
        WorkManager workManager = WorkManager.getInstance(context.getApplicationContext());
        workManager.cancelUniqueWork(LEGACY_RECORD);
        workManager.cancelUniqueWork(LEGACY_UPLOAD_ONCE);
    }

    private static PeriodicWorkRequest request(Context context) {
        int minutes = UploadConfig.intervalMinutes(context);
        return new PeriodicWorkRequest.Builder(UploadWorker.class, minutes, TimeUnit.MINUTES)
                .setConstraints(networkConstraints())
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
                .build();
    }

    private static Constraints networkConstraints() {
        return new Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build();
    }
}
