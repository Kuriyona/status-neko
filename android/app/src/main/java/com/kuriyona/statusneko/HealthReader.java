package com.kuriyona.statusneko;

import android.content.Context;

import androidx.health.connect.client.HealthConnectClient;
import androidx.health.connect.client.permission.HealthPermission;
import androidx.health.connect.client.records.HeartRateRecord;
import androidx.health.connect.client.records.Record;
import androidx.health.connect.client.records.SleepSessionRecord;
import androidx.health.connect.client.records.StepsRecord;
import androidx.health.connect.client.request.ReadRecordsRequest;
import androidx.health.connect.client.response.ReadRecordsResponse;
import androidx.health.connect.client.time.TimeRangeFilter;

import org.json.JSONException;
import org.json.JSONObject;

import java.time.Instant;
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

import kotlin.ResultKt;
import kotlin.coroutines.Continuation;
import kotlin.coroutines.CoroutineContext;
import kotlin.coroutines.EmptyCoroutineContext;
import kotlin.coroutines.intrinsics.IntrinsicsKt;
import kotlin.jvm.JvmClassMappingKt;

/**
 * Reads heart rate, steps and sleep from Health Connect.
 * Health Connect's client API is coroutine based; calls are bridged to blocking ones and must run
 * off the main thread.
 */
public final class HealthReader {

    public static final String READ_HEART_RATE =
            HealthPermission.getReadPermission(
                    JvmClassMappingKt.getKotlinClass(HeartRateRecord.class));
    public static final String READ_STEPS =
            HealthPermission.getReadPermission(
                    JvmClassMappingKt.getKotlinClass(StepsRecord.class));
    public static final String READ_SLEEP =
            HealthPermission.getReadPermission(
                    JvmClassMappingKt.getKotlinClass(SleepSessionRecord.class));
    public static final String READ_BACKGROUND =
            "android.permission.health.READ_HEALTH_DATA_IN_BACKGROUND";

    public static final Set<String> PERMISSIONS;

    static {
        Set<String> permissions = new LinkedHashSet<>();
        permissions.add(READ_HEART_RATE);
        permissions.add(READ_STEPS);
        permissions.add(READ_SLEEP);
        permissions.add(READ_BACKGROUND);
        PERMISSIONS = Collections.unmodifiableSet(permissions);
    }

    private static final DateTimeFormatter TIME_FORMAT =
            DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US);
    private static final int PAGE_SIZE = 1000;

    private HealthReader() {
    }

    public static final class Snapshot {
        public final boolean sdkAvailable;
        public final boolean anyPermission;
        public final Long heartBpm;
        public final Instant heartAt;
        public final Long steps;
        public final Instant stepsAt;
        public final Long sleepMinutes;
        public final LocalDate sleepDate;

        Snapshot(boolean sdkAvailable, boolean anyPermission, Long heartBpm, Instant heartAt,
                 Long steps, Instant stepsAt, Long sleepMinutes, LocalDate sleepDate) {
            this.sdkAvailable = sdkAvailable;
            this.anyPermission = anyPermission;
            this.heartBpm = heartBpm;
            this.heartAt = heartAt;
            this.steps = steps;
            this.stepsAt = stepsAt;
            this.sleepMinutes = sleepMinutes;
            this.sleepDate = sleepDate;
        }

        public boolean hasData() {
            return heartBpm != null || steps != null || sleepMinutes != null;
        }
    }

    public static int sdkStatus(Context context) {
        try {
            return HealthConnectClient.getSdkStatus(context);
        } catch (RuntimeException e) {
            return HealthConnectClient.SDK_UNAVAILABLE;
        }
    }

    /** Blocking; call off the main thread. */
    public static Snapshot read(Context context) {
        int status = sdkStatus(context);
        if (status != HealthConnectClient.SDK_AVAILABLE) {
            return new Snapshot(false, false, null, null, null, null, null, null);
        }
        HealthConnectClient client = client(context);
        if (client == null) {
            return new Snapshot(false, false, null, null, null, null, null, null);
        }
        Set<String> granted;
        try {
            granted = await(continuation ->
                    client.getPermissionController().getGrantedPermissions(continuation));
        } catch (RuntimeException e) {
            granted = Collections.emptySet();
        }

        Instant now = Instant.now();
        ZoneId zone = ZoneId.systemDefault();

        Long heartBpm = null;
        Instant heartAt = null;
        if (granted.contains(READ_HEART_RATE)) {
            HeartRateRecord.Sample sample = latestHeartRate(client, now.minusSeconds(7 * 86400L), now);
            if (sample != null) {
                heartBpm = sample.getBeatsPerMinute();
                heartAt = sample.getTime();
            }
        }

        Long steps = null;
        Instant stepsAt = null;
        if (granted.contains(READ_STEPS)) {
            Instant dayStart = LocalDate.now(zone).atStartOfDay(zone).toInstant();
            StepsSummary summary = todaySteps(client, dayStart, now);
            if (summary != null) {
                steps = summary.count;
                stepsAt = summary.at;
            }
        }

        Long sleepMinutes = null;
        LocalDate sleepDate = null;
        if (granted.contains(READ_SLEEP)) {
            SleepSummary summary = recentSleep(client, now.minusSeconds(8 * 86400L), now, zone);
            if (summary != null) {
                sleepMinutes = summary.minutes;
                sleepDate = summary.date;
            }
        }

        return new Snapshot(true, !granted.isEmpty(), heartBpm, heartAt,
                steps, stepsAt, sleepMinutes, sleepDate);
    }

    /** Health Connect portion of the upload payload; null when permission/availability is missing. */
    public static JSONObject uploadJson(Context context) {
        Snapshot snapshot = read(context);
        if (!snapshot.sdkAvailable || !snapshot.anyPermission) {
            return null;
        }
        try {
            JSONObject health = new JSONObject();
            if (snapshot.heartBpm != null && snapshot.heartAt != null) {
                JSONObject heart = new JSONObject();
                heart.put("bpm", snapshot.heartBpm);
                heart.put("at", format(snapshot.heartAt));
                health.put("heartRate", heart);
            } else {
                health.put("heartRate", JSONObject.NULL);
            }
            if (snapshot.steps != null && snapshot.stepsAt != null) {
                JSONObject steps = new JSONObject();
                steps.put("count", snapshot.steps);
                steps.put("at", format(snapshot.stepsAt));
                health.put("steps", steps);
            } else {
                health.put("steps", JSONObject.NULL);
            }
            if (snapshot.sleepMinutes != null && snapshot.sleepDate != null) {
                JSONObject sleep = new JSONObject();
                sleep.put("minutes", snapshot.sleepMinutes);
                sleep.put("date", snapshot.sleepDate.toString());
                health.put("sleep", sleep);
            } else {
                health.put("sleep", JSONObject.NULL);
            }
            return health;
        } catch (JSONException e) {
            return null;
        }
    }

    private static String format(Instant instant) {
        return TIME_FORMAT.format(
                OffsetDateTime.ofInstant(instant, ZoneId.systemDefault()));
    }

    private static HealthConnectClient client(Context context) {
        try {
            return HealthConnectClient.getOrCreate(context);
        } catch (RuntimeException e) {
            return null;
        }
    }

    private static HeartRateRecord.Sample latestHeartRate(
            HealthConnectClient client, Instant start, Instant end) {
        try {
            TimeRangeFilter filter = TimeRangeFilter.between(start, end);
            String token = null;
            HeartRateRecord.Sample latest = null;
            for (int page = 0; page < 10; page++) {
                ReadRecordsRequest<HeartRateRecord> request = request(
                        HeartRateRecord.class, filter, token);
                ReadRecordsResponse<HeartRateRecord> response = readRecords(client, request);
                for (HeartRateRecord record : response.getRecords()) {
                    for (HeartRateRecord.Sample sample : record.getSamples()) {
                        if (latest == null || sample.getTime().isAfter(latest.getTime())) {
                            latest = sample;
                        }
                    }
                }
                token = response.getPageToken();
                if (token == null) {
                    break;
                }
            }
            return latest;
        } catch (RuntimeException e) {
            return null;
        }
    }

    private static final class StepsSummary {
        final long count;
        final Instant at;

        StepsSummary(long count, Instant at) {
            this.count = count;
            this.at = at;
        }
    }

    private static StepsSummary todaySteps(
            HealthConnectClient client, Instant start, Instant end) {
        try {
            TimeRangeFilter filter = TimeRangeFilter.between(start, end);
            String token = null;
            long count = 0;
            Instant latest = null;
            for (int page = 0; page < 10; page++) {
                ReadRecordsRequest<StepsRecord> request = request(StepsRecord.class, filter, token);
                ReadRecordsResponse<StepsRecord> response = readRecords(client, request);
                for (StepsRecord record : response.getRecords()) {
                    count += record.getCount();
                    if (latest == null || record.getEndTime().isAfter(latest)) {
                        latest = record.getEndTime();
                    }
                }
                token = response.getPageToken();
                if (token == null) {
                    break;
                }
            }
            if (latest == null) {
                return null;
            }
            return new StepsSummary(count, latest);
        } catch (RuntimeException e) {
            return null;
        }
    }

    private static final class SleepSummary {
        final long minutes;
        final LocalDate date;

        SleepSummary(long minutes, LocalDate date) {
            this.minutes = minutes;
            this.date = date;
        }
    }

    /** Sleep total of the most recent date (by wake time) that has data. */
    private static SleepSummary recentSleep(
            HealthConnectClient client, Instant start, Instant end, ZoneId zone) {
        try {
            TimeRangeFilter filter = TimeRangeFilter.between(start, end);
            String token = null;
            LocalDate newest = null;
            List<SleepSessionRecord> records = new ArrayList<>();
            for (int page = 0; page < 10; page++) {
                ReadRecordsRequest<SleepSessionRecord> request =
                        request(SleepSessionRecord.class, filter, token);
                ReadRecordsResponse<SleepSessionRecord> response = readRecords(client, request);
                for (SleepSessionRecord record : response.getRecords()) {
                    records.add(record);
                    LocalDate date = record.getEndTime().atZone(zone).toLocalDate();
                    if (newest == null || date.isAfter(newest)) {
                        newest = date;
                    }
                }
                token = response.getPageToken();
                if (token == null) {
                    break;
                }
            }
            if (newest == null) {
                return null;
            }
            long seconds = 0;
            for (SleepSessionRecord record : records) {
                LocalDate date = record.getEndTime().atZone(zone).toLocalDate();
                if (date.equals(newest)) {
                    seconds += Math.max(0,
                            record.getEndTime().getEpochSecond()
                                    - record.getStartTime().getEpochSecond());
                }
            }
            return new SleepSummary(Math.round(seconds / 60.0), newest);
        } catch (RuntimeException e) {
            return null;
        }
    }

    private static <T extends Record> ReadRecordsRequest<T> request(
            Class<T> type, TimeRangeFilter filter, String token) {
        return new ReadRecordsRequest<>(
                JvmClassMappingKt.getKotlinClass(type), filter,
                Collections.emptySet(), true, PAGE_SIZE, token);
    }

    private static <T extends Record> ReadRecordsResponse<T> readRecords(
            HealthConnectClient client, ReadRecordsRequest<T> request) {
        return await(continuation -> client.readRecords(request, continuation));
    }

    private interface Suspending<T> {
        Object run(Continuation<? super T> continuation);
    }

    /** Bridges a Health Connect suspend function to a blocking call. */
    @SuppressWarnings("unchecked")
    private static <T> T await(Suspending<T> block) {
        final Object[] value = new Object[1];
        final Throwable[] failure = new Throwable[1];
        final CountDownLatch latch = new CountDownLatch(1);
        Continuation<T> continuation = new Continuation<T>() {
            @Override
            public CoroutineContext getContext() {
                return EmptyCoroutineContext.INSTANCE;
            }

            @Override
            public void resumeWith(Object result) {
                try {
                    ResultKt.throwOnFailure(result);
                    value[0] = result;
                } catch (Throwable t) {
                    failure[0] = t;
                } finally {
                    latch.countDown();
                }
            }
        };
        Object immediate;
        try {
            immediate = block.run(continuation);
        } catch (Throwable t) {
            failure[0] = t;
            latch.countDown();
            immediate = null;
        }
        if (failure[0] != null) {
            throw new IllegalStateException(failure[0]);
        }
        // A suspend function that completes without suspending returns its value directly and
        // never calls resumeWith; only wait on the latch when it suspended.
        if (immediate != IntrinsicsKt.getCOROUTINE_SUSPENDED()) {
            return (T) immediate;
        }
        try {
            if (!latch.await(20, TimeUnit.SECONDS)) {
                throw new IllegalStateException("Health Connect 读取超时");
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("interrupted", e);
        }
        if (failure[0] != null) {
            throw new IllegalStateException(failure[0]);
        }
        return (T) value[0];
    }
}
