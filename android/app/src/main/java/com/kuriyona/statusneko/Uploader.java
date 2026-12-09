package com.kuriyona.statusneko;

import android.content.Context;
import android.content.pm.PackageManager;
import android.os.Build;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.time.OffsetDateTime;
import java.time.format.DateTimeFormatter;
import java.util.Date;
import java.util.List;
import java.util.Locale;

/** Builds and POSTs the status payload. Runs off the main thread. */
public final class Uploader {

    private static final String CLIENT = "status-neko-android";
    private static final int SCHEMA_VERSION = 1;
    private static final DateTimeFormatter TIME_FORMAT =
            DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US);

    private Uploader() {
    }

    public static final class Result {
        public final boolean ok;
        public final boolean retryable;
        public final String message;

        private Result(boolean ok, boolean retryable, String message) {
            this.ok = ok;
            this.retryable = retryable;
            this.message = message;
        }

        static Result success() {
            return new Result(true, false, "");
        }

        static Result failure(String message, boolean retryable) {
            return new Result(false, retryable, message);
        }
    }

    public static Result upload(Context context) {
        return upload(context, "merge");
    }

    public static Result upload(Context context, String mode) {
        List<UploadConfig.Endpoint> endpoints = UploadConfig.enabledEndpoints(context);
        if (endpoints.isEmpty()) {
            return Result.failure("未启用任何上传端点", false);
        }
        byte[] body;
        try {
            body = buildBody(context, mode).toString().getBytes(StandardCharsets.UTF_8);
        } catch (JSONException e) {
            return Result.failure("构造请求失败：" + e.getMessage(), false);
        }
        for (UploadConfig.Endpoint endpoint : endpoints) {
            Result result = post(context, endpoint, body);
            if (!result.ok) {
                return result;
            }
        }
        return Result.success();
    }

    private static Result post(Context context, UploadConfig.Endpoint endpoint, byte[] body) {
        String url = endpoint.url.trim();
        String token = endpoint.token.trim();
        if (url.isEmpty()) {
            return Result.failure("未配置上传地址", false);
        }
        if (!url.startsWith("http://") && !url.startsWith("https://")) {
            return Result.failure("上传地址需以 http:// 或 https:// 开头", false);
        }
        if (token.isEmpty()) {
            return Result.failure("未配置 X-Auth-Token", false);
        }

        HttpURLConnection connection = null;
        try {
            connection = (HttpURLConnection) new URL(url).openConnection();
            connection.setRequestMethod("POST");
            connection.setConnectTimeout(10000);
            connection.setReadTimeout(15000);
            connection.setDoOutput(true);
            connection.setFixedLengthStreamingMode(body.length);
            connection.setRequestProperty("Content-Type", "application/json; charset=utf-8");
            connection.setRequestProperty("Accept", "application/json");
            connection.setRequestProperty("X-Auth-Token", token);
            connection.setRequestProperty("User-Agent",
                    CLIENT + "/" + versionName(context));
            try (OutputStream out = connection.getOutputStream()) {
                out.write(body);
            }

            int code = connection.getResponseCode();
            String response = readAll(code >= 400
                    ? connection.getErrorStream()
                    : connection.getInputStream());
            if (code >= 200 && code < 300) {
                return Result.success();
            }
            boolean retryable = code >= 500 || code == 429 || code == 408;
            return Result.failure(errorMessage(code, response), retryable);
        } catch (IOException e) {
            return Result.failure("网络请求失败：" + describe(e), true);
        } finally {
            if (connection != null) {
                connection.disconnect();
            }
        }
    }

    private static JSONObject buildBody(Context context, String mode)
            throws JSONException {
        JSONObject body = new JSONObject();
        body.put("schemaVersion", SCHEMA_VERSION);
        body.put("client", CLIENT);
        body.put("version", versionName(context));
        body.put("platform", "android");
        body.put("deviceName", Build.MODEL == null || Build.MODEL.isEmpty()
                ? "android" : Build.MODEL);
        String customName = UploadConfig.customName(context).trim();
        if (!customName.isEmpty()) {
            body.put("customName", customName);
        }
        body.put("sentAt", OffsetDateTime.now().format(TIME_FORMAT));
        body.put("mode", "overwrite".equals(mode) ? "overwrite" : "merge");
        body.put("payload", buildPayload(context));
        return body;
    }

    private static JSONObject buildPayload(Context context) throws JSONException {
        JSONObject payload = new JSONObject();

        int[] battery = Recorder.batteryStatus(context);
        JSONObject batteryJson = new JSONObject();
        batteryJson.put("percent", battery[0] >= 0 ? battery[0] : JSONObject.NULL);
        batteryJson.put("charging", battery[1] == 1);
        payload.put("battery", batteryJson);

        JSONObject network = new JSONObject();
        network.put("type", Recorder.networkTypeCode(context));
        payload.put("network", network);

        if (!Recorder.hasUsageAccess(context)) {
            payload.put("screenUsage", JSONObject.NULL);
        } else {
            List<Recorder.DailyScreen> days = Recorder.weeklyScreenTime(context);
            JSONArray usage = new JSONArray();
            SimpleDateFormat dateFormat =
                    new SimpleDateFormat("yyyy-MM-dd", Locale.US);
            for (Recorder.DailyScreen day : days) {
                JSONObject item = new JSONObject();
                item.put("date", dateFormat.format(new Date(day.dayStart)));
                item.put("screenOnSec",
                        Math.max(0, Math.round(day.minutes * 60)));
                usage.put(item);
            }
            payload.put("screenUsage", usage);
        }
        return payload;
    }

    private static String versionName(Context context) {
        try {
            String version = context.getPackageManager()
                    .getPackageInfo(context.getPackageName(), 0).versionName;
            return version == null || version.isEmpty() ? "0.2.0" : version;
        } catch (PackageManager.NameNotFoundException e) {
            return "0.2.0";
        }
    }

    private static String readAll(InputStream stream) throws IOException {
        if (stream == null) {
            return "";
        }
        try (InputStream in = stream;
             ByteArrayOutputStream out = new ByteArrayOutputStream()) {
            byte[] buffer = new byte[4096];
            int read;
            while ((read = in.read(buffer)) != -1) {
                out.write(buffer, 0, read);
                if (out.size() >= 64 * 1024) {
                    break;
                }
            }
            return out.toString(StandardCharsets.UTF_8.name());
        }
    }

    private static String errorMessage(int code, String response) {
        try {
            JSONObject error = new JSONObject(response).optJSONObject("error");
            if (error != null) {
                String message = error.optString("message", "");
                if (!message.isEmpty()) {
                    return message;
                }
                String id = error.optString("code", "");
                if (!id.isEmpty()) {
                    return "HTTP " + code + ": " + id;
                }
            }
        } catch (JSONException ignored) {
            // not an API error body
        }
        return "HTTP " + code;
    }

    private static String describe(IOException e) {
        String message = e.getMessage();
        return message == null || message.isEmpty()
                ? e.getClass().getSimpleName() : message;
    }
}
