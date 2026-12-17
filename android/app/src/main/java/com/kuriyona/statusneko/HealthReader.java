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

import org.json.JSONArray;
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
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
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
    private static final int MAX_PAGES = 100;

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
        Set<String> granted = grantedPermissions(client);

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

    private static final class HeartSample {
        final long bpm;
        final Instant at;

        HeartSample(long bpm, Instant at) {
            this.bpm = bpm;
            this.at = at;
        }
    }

    private static final class DayHealth {
        long steps;
        final List<HeartSample> heartRate = new ArrayList<>();
        final List<SleepSessionRecord> sleep = new ArrayList<>();
    }

    /**
     * Health Connect portion of the upload payload: up to seven days keyed by local date.
     * {@code sinceMillis} is the start of the last successful upload day; 0 means all seven days.
     * The day before the window is also included so overnight sleep sessions that started
     * before midnight, or synced a day late, are not dropped. Returns null when Health Connect
     * or its permissions are unavailable.
     */
    public static JSONObject uploadJson(Context context, long sinceMillis) {
        if (sdkStatus(context) != HealthConnectClient.SDK_AVAILABLE) {
            return null;
        }
        HealthConnectClient client = client(context);
        if (client == null) {
            return null;
        }
        Set<String> granted = grantedPermissions(client);
        if (!granted.contains(READ_STEPS) && !granted.contains(READ_HEART_RATE)
                && !granted.contains(READ_SLEEP)) {
            return null;
        }

        Instant now = Instant.now();
        ZoneId zone = ZoneId.systemDefault();
        LocalDate today = now.atZone(zone).toLocalDate();
        LocalDate firstDate = today.minusDays(6);
        if (sinceMillis > 0) {
            LocalDate sinceDate =
                    Instant.ofEpochMilli(sinceMillis).atZone(zone).toLocalDate();
            LocalDate windowStart = sinceDate.minusDays(1);
            if (windowStart.isAfter(firstDate)) {
                firstDate = windowStart;
            }
        }
        if (firstDate.isAfter(today)) {
            firstDate = today;
        }
        // Query one extra day so sessions grouped on firstDate but starting the previous
        // evening are still returned.
        Instant start = firstDate.minusDays(1).atStartOfDay(zone).toInstant();

        Map<LocalDate, DayHealth> days = new TreeMap<>();
        for (LocalDate date = firstDate; !date.isAfter(today); date = date.plusDays(1)) {
            days.put(date, new DayHealth());
        }

        boolean stepsRead = granted.contains(READ_STEPS)
                && readSteps(client, start, now, zone, days);
        boolean heartRead = granted.contains(READ_HEART_RATE)
                && readHeartRate(client, start, now, zone, days);
        boolean sleepRead = granted.contains(READ_SLEEP)
                && readSleep(client, start, now, zone, days);

        try {
            JSONArray daysJson = new JSONArray();
            for (Map.Entry<LocalDate, DayHealth> entry : days.entrySet()) {
                DayHealth day = entry.getValue();
                JSONObject item = new JSONObject();
                item.put("date", entry.getKey().toString());
                if (stepsRead) {
                    item.put("steps", day.steps);
                }
                if (heartRead) {
                    item.put("heartRate", heartRateJson(day.heartRate));
                }
                if (sleepRead) {
                    item.put("sleep", sleepJson(day.sleep));
                }
                daysJson.put(item);
            }
            JSONObject health = new JSONObject();
            health.put("days", daysJson);
            return health;
        } catch (JSONException e) {
            return null;
        }
    }

    private static boolean readSteps(HealthConnectClient client, Instant start, Instant end,
                                     ZoneId zone, Map<LocalDate, DayHealth> days) {
        try {
            String token = null;
            for (int page = 0; page < MAX_PAGES; page++) {
                ReadRecordsResponse<StepsRecord> response = readRecords(client,
                        request(StepsRecord.class, TimeRangeFilter.between(start, end), token));
                for (StepsRecord record : response.getRecords()) {
                    DayHealth day = days.get(record.getStartTime().atZone(zone).toLocalDate());
                    if (day != null) {
                        day.steps += record.getCount();
                    }
                }
                token = response.getPageToken();
                if (token == null) {
                    break;
                }
            }
            return true;
        } catch (RuntimeException e) {
            return false;
        }
    }

    private static boolean readHeartRate(HealthConnectClient client, Instant start, Instant end,
                                         ZoneId zone, Map<LocalDate, DayHealth> days) {
        try {
            String token = null;
            for (int page = 0; page < MAX_PAGES; page++) {
                ReadRecordsResponse<HeartRateRecord> response = readRecords(client,
                        request(HeartRateRecord.class, TimeRangeFilter.between(start, end), token));
                for (HeartRateRecord record : response.getRecords()) {
                    for (HeartRateRecord.Sample sample : record.getSamples()) {
                        DayHealth day = days.get(sample.getTime().atZone(zone).toLocalDate());
                        if (day != null) {
                            day.heartRate.add(
                                    new HeartSample(sample.getBeatsPerMinute(), sample.getTime()));
                        }
                    }
                }
                token = response.getPageToken();
                if (token == null) {
                    break;
                }
            }
            for (DayHealth day : days.values()) {
                Collections.sort(day.heartRate, (a, b) -> a.at.compareTo(b.at));
            }
            return true;
        } catch (RuntimeException e) {
            return false;
        }
    }

    private static boolean readSleep(HealthConnectClient client, Instant start, Instant end,
                                     ZoneId zone, Map<LocalDate, DayHealth> days) {
        try {
            String token = null;
            for (int page = 0; page < MAX_PAGES; page++) {
                ReadRecordsResponse<SleepSessionRecord> response = readRecords(client,
                        request(SleepSessionRecord.class,
                                TimeRangeFilter.between(start, end), token));
                for (SleepSessionRecord record : response.getRecords()) {
                    DayHealth day = days.get(record.getEndTime().atZone(zone).toLocalDate());
                    if (day != null) {
                        day.sleep.add(record);
                    }
                }
                token = response.getPageToken();
                if (token == null) {
                    break;
                }
            }
            for (DayHealth day : days.values()) {
                Collections.sort(day.sleep,
                        (a, b) -> a.getStartTime().compareTo(b.getStartTime()));
            }
            return true;
        } catch (RuntimeException e) {
            return false;
        }
    }

    private static JSONArray heartRateJson(List<HeartSample> samples) throws JSONException {
        JSONArray array = new JSONArray();
        for (HeartSample sample : samples) {
            JSONObject item = new JSONObject();
            item.put("bpm", sample.bpm);
            item.put("at", format(sample.at));
            array.put(item);
        }
        return array;
    }

    private static JSONArray sleepJson(List<SleepSessionRecord> sessions) throws JSONException {
        JSONArray array = new JSONArray();
        for (SleepSessionRecord session : sessions) {
            JSONObject item = new JSONObject();
            item.put("start", format(session.getStartTime()));
            item.put("end", format(session.getEndTime()));
            long seconds = Math.max(0,
                    session.getEndTime().getEpochSecond() - session.getStartTime().getEpochSecond());
            item.put("minutes", Math.round(seconds / 60.0));
            JSONArray stages = new JSONArray();
            for (SleepSessionRecord.Stage stage : session.getStages()) {
                JSONObject entry = new JSONObject();
                String name = SleepSessionRecord.STAGE_TYPE_INT_TO_STRING_MAP.get(stage.getStage());
                entry.put("stage", name == null ? "unknown" : name);
                entry.put("start", format(stage.getStartTime()));
                entry.put("end", format(stage.getEndTime()));
                stages.put(entry);
            }
            item.put("stages", stages);
            array.put(item);
        }
        return array;
    }

    private static Set<String> grantedPermissions(HealthConnectClient client) {
        try {
            return await(continuation ->
                    client.getPermissionController().getGrantedPermissions(continuation));
        } catch (RuntimeException e) {
            return Collections.emptySet();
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
