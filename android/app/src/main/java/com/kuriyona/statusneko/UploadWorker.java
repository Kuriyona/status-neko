package com.kuriyona.statusneko;

import android.content.Context;

import androidx.annotation.NonNull;
import androidx.work.Worker;
import androidx.work.WorkerParameters;

public class UploadWorker extends Worker {

    public UploadWorker(@NonNull Context appContext, @NonNull WorkerParameters params) {
        super(appContext, params);
    }

    @NonNull
    @Override
    public Result doWork() {
        Context context = getApplicationContext();
        if (!UploadConfig.isEnabled(context)) {
            return Result.success();
        }
        Uploader.Result result = Uploader.upload(context,
                Uploader.MODE_MERGE, Uploader.SCOPE_INCREMENTAL, Uploader.TRIGGER_AUTO);
        if (result.ok) {
            return Result.success();
        }
        if (result.retryable && getRunAttemptCount() < 5) {
            return Result.retry();
        }
        return Result.failure();
    }
}
