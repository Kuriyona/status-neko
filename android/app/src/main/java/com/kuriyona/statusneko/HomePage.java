package com.kuriyona.statusneko;

import android.app.AlertDialog;
import android.content.Intent;
import android.provider.Settings;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import androidx.health.connect.client.HealthConnectClient;

import com.google.android.material.button.MaterialButton;
import com.google.android.material.materialswitch.MaterialSwitch;
import com.google.android.material.progressindicator.LinearProgressIndicator;

import java.text.SimpleDateFormat;
import java.time.Instant;
import java.time.LocalDate;
import java.time.ZoneId;
import java.util.Calendar;
import java.util.Date;
import java.util.List;
import java.util.Locale;

/** 首页：上传入口、实时状态、屏幕时间与健康数据。 */
final class HomePage {

    private final MainActivity host;
    private final ScrollView view;

    private TextView batteryValue;
    private TextView networkValue;
    private TextView ringValue;
    private TextView dndValue;

    private LinearLayout endpointList;
    private MaterialSwitch autoToggle;
    private TextView uploadStatus;
    private boolean syncingToggle;

    private LinearLayout screenRows;
    private TextView screenHint;
    private MaterialButton grantScreenButton;

    private TextView heartValue;
    private TextView stepsValue;
    private TextView sleepValue;
    private TextView healthHint;
    private MaterialButton healthButton;

    private final SimpleDateFormat clockFormat =
            new SimpleDateFormat("HH:mm", Locale.getDefault());

    HomePage(MainActivity host) {
        this.host = host;
        this.view = build();
    }

    View view() {
        return view;
    }

    void onShow() {
        syncAutoToggle();
        renderEndpoints();
        refreshUploadStatus();
        refreshLive();
        refreshSlow();
    }

    private ScrollView build() {
        ScrollView scroll = new ScrollView(host);
        scroll.setFillViewport(true);
        LinearLayout root = new LinearLayout(host);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = Ui.dp(host, 20);
        root.setPadding(pad, pad, pad, Ui.dp(host, 32));
        scroll.addView(root);

        root.addView(Ui.text(host, "Status Neko",
                com.google.android.material.R.style.TextAppearance_Material3_HeadlineMedium));
        TextView subtitle = Ui.muted(host, "上传 · 实时状态 · 屏幕与健康",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        subtitle.setPadding(0, Ui.dp(host, 2), 0, Ui.dp(host, 16));
        root.addView(subtitle);

        buildUploadCard(root);
        buildLiveCard(root);
        buildScreenCard(root);
        buildHealthCard(root);
        return scroll;
    }

    private void buildUploadCard(LinearLayout root) {
        LinearLayout content = Ui.card(host, root);
        Ui.sectionTitle(host, content, "上传", "手动上传不受自动上传开关限制");

        endpointList = new LinearLayout(host);
        endpointList.setOrientation(LinearLayout.VERTICAL);
        content.addView(endpointList);

        autoToggle = new MaterialSwitch(host);
        autoToggle.setOnCheckedChangeListener((buttonView, checked) -> {
            if (syncingToggle) {
                return;
            }
            if (checked && UploadConfig.enabledEndpoints(host).isEmpty()) {
                host.toast("请先配置并启用至少一个上传端点");
                syncAutoToggle();
                return;
            }
            UploadConfig.setEnabled(host, checked);
            Scheduler.setUploadEnabled(host, checked);
            host.toast(checked ? "已开启自动上传" : "已关闭自动上传");
            refreshUploadStatus();
        });
        LinearLayout.LayoutParams toggleParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        toggleParams.topMargin = Ui.dp(host, 8);
        content.addView(autoToggle, toggleParams);

        uploadStatus = Ui.muted(host, "",
                com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
        uploadStatus.setPadding(Ui.dp(host, 12), 0, 0, 0);
        content.addView(uploadStatus);

        LinearLayout actions = new LinearLayout(host);
        actions.setGravity(Gravity.CENTER_VERTICAL);
        actions.setPadding(0, Ui.dp(host, 8), 0, 0);

        MaterialButton upload = new MaterialButton(host);
        upload.setText("立即上传");
        upload.setOnClickListener(v -> askScope());
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        params.rightMargin = Ui.dp(host, 8);
        actions.addView(upload, params);

        MaterialButton overwrite = Ui.textButton(host, "覆盖上传");
        overwrite.setOnClickListener(v -> confirmOverwrite());
        actions.addView(overwrite);
        content.addView(actions);
    }

    private void askScope() {
        new AlertDialog.Builder(host)
                .setTitle("立即上传")
                .setItems(new String[]{
                        "增量（只发尚未上传的日期）",
                        "最近 7 天（全量重发）"
                }, (dialog, which) -> host.uploadNow(which == 0
                        ? Uploader.SCOPE_INCREMENTAL
                        : Uploader.SCOPE_SEVEN_DAYS))
                .show();
    }

    private void confirmOverwrite() {
        new AlertDialog.Builder(host)
                .setTitle("覆盖上传")
                .setMessage("将清空服务端该设备的历史数据，只保留本次内容。")
                .setPositiveButton("覆盖", (dialog, which) -> host.overwriteNow())
                .setNegativeButton("取消", null)
                .show();
    }

    private void renderEndpoints() {
        endpointList.removeAllViews();
        List<UploadConfig.Endpoint> endpoints = UploadConfig.endpoints(host);
        boolean configured = false;
        for (int i = 0; i < endpoints.size(); i++) {
            final UploadConfig.Endpoint endpoint = endpoints.get(i);
            if (endpoint.url.trim().isEmpty()) {
                continue;
            }
            configured = true;
            endpointList.addView(endpointRow(endpoint, i));
        }
        if (!configured) {
            TextView empty = Ui.muted(host, "尚未配置上传端点",
                    com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
            empty.setPadding(0, Ui.dp(host, 8), 0, 0);
            endpointList.addView(empty);
            MaterialButton goSettings = Ui.textButton(host, "前往设置");
            goSettings.setOnClickListener(v -> host.goToSettings());
            endpointList.addView(goSettings);
        }
    }

    private View endpointRow(UploadConfig.Endpoint endpoint, final int index) {
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(0, Ui.dp(host, 4), 0, Ui.dp(host, 4));

        MaterialSwitch enabled = new MaterialSwitch(host);
        enabled.setChecked(endpoint.enabled);
        enabled.setContentDescription("启用端点 " + (index + 1));
        row.addView(enabled);

        TextView summary = Ui.text(host, endpointSummary(endpoint),
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        summary.setMaxLines(1);
        summary.setPadding(Ui.dp(host, 10), 0, 0, 0);
        summary.setAlpha(endpoint.enabled ? 1f : 0.6f);
        row.addView(summary, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        enabled.setOnCheckedChangeListener((buttonView, checked) -> {
            List<UploadConfig.Endpoint> endpoints = UploadConfig.endpoints(host);
            if (index < endpoints.size()) {
                endpoints.get(index).enabled = checked;
                UploadConfig.saveEndpoints(host, endpoints);
            }
            summary.setAlpha(checked ? 1f : 0.6f);
            refreshUploadStatus();
        });
        return row;
    }

    private void syncAutoToggle() {
        syncingToggle = true;
        autoToggle.setText("自动上传 · 每 " + UploadConfig.intervalMinutes(host) + " 分钟");
        autoToggle.setChecked(UploadConfig.isEnabled(host));
        syncingToggle = false;
    }

    private void buildLiveCard(LinearLayout root) {
        LinearLayout content = Ui.card(host, root);
        Ui.sectionTitle(host, content, "实时数据", null);
        batteryValue = Ui.valueRow(host, content, "电量");
        networkValue = Ui.valueRow(host, content, "网络");
        ringValue = Ui.valueRow(host, content, "声音模式");
        dndValue = Ui.valueRow(host, content, "免打扰");
    }

    private void buildScreenCard(LinearLayout root) {
        LinearLayout content = Ui.card(host, root);
        Ui.sectionTitle(host, content, "最近 7 天屏幕时间", "仅设备亮屏总时长，不记录应用明细");

        screenRows = new LinearLayout(host);
        screenRows.setOrientation(LinearLayout.VERTICAL);
        content.addView(screenRows);

        screenHint = Ui.muted(host, "",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        screenHint.setPadding(0, Ui.dp(host, 8), 0, Ui.dp(host, 8));
        screenHint.setVisibility(View.GONE);
        content.addView(screenHint);

        grantScreenButton = new MaterialButton(host);
        grantScreenButton.setText("授予屏幕使用权限");
        grantScreenButton.setVisibility(View.GONE);
        grantScreenButton.setOnClickListener(v -> host.startActivity(
                new Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)));
        content.addView(grantScreenButton);
    }

    private void buildHealthCard(LinearLayout root) {
        LinearLayout content = Ui.card(host, root);
        Ui.sectionTitle(host, content, "健康数据", "来自 Health Connect");
        heartValue = Ui.valueRow(host, content, "最新心率");
        stepsValue = Ui.valueRow(host, content, "今日步数");
        sleepValue = Ui.valueRow(host, content, "最近睡眠");

        healthHint = Ui.muted(host, "",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        healthHint.setPadding(0, Ui.dp(host, 8), 0, Ui.dp(host, 8));
        healthHint.setVisibility(View.GONE);
        content.addView(healthHint);

        healthButton = new MaterialButton(host);
        healthButton.setText("连接健康数据");
        healthButton.setVisibility(View.GONE);
        healthButton.setOnClickListener(v -> host.requestHealthPermissions());
        content.addView(healthButton);
    }

    void refreshLive() {
        Recorder.Status status = Recorder.read(host);
        batteryValue.setText(status.batteryPercent >= 0
                ? status.batteryPercent + "%" + (status.charging ? " · 充电中" : "")
                : "未知");
        networkValue.setText(status.network);
        ringValue.setText(Recorder.ringModeLabel(status.ringMode));
        dndValue.setText(status.doNotDisturb ? "已开启" : "已关闭");
    }

    void refreshSlow() {
        new Thread(() -> {
            final boolean granted = Recorder.hasUsageAccess(host);
            final List<Recorder.DailyScreen> days = granted
                    ? Recorder.weeklyScreenTime(host) : null;
            final HealthReader.Snapshot health = HealthReader.read(host);
            host.runOnUiThread(() -> {
                if (host.isFinishing()) {
                    return;
                }
                renderScreenTime(granted, days);
                renderHealth(health);
            });
        }, "home-refresh").start();
    }

    void refreshUploadStatus() {
        String error = UploadConfig.lastError(host);
        long successAt = UploadConfig.lastSuccessAt(host);
        if (!error.isEmpty()) {
            uploadStatus.setText("最近失败：" + error);
        } else if (successAt > 0) {
            uploadStatus.setText("上次成功：" + clockFormat.format(new Date(successAt)));
        } else {
            uploadStatus.setText(UploadConfig.isEnabled(host) ? "尚未上传" : "尚未手动上传");
        }
    }

    private void renderScreenTime(boolean granted, List<Recorder.DailyScreen> days) {
        screenRows.removeAllViews();
        if (!granted) {
            screenHint.setText("未授予屏幕使用权限，无法读取每日屏幕时间。");
            screenHint.setVisibility(View.VISIBLE);
            grantScreenButton.setVisibility(View.VISIBLE);
            return;
        }
        grantScreenButton.setVisibility(View.GONE);
        if (days == null || days.isEmpty()) {
            screenHint.setText("暂无屏幕使用数据。");
            screenHint.setVisibility(View.VISIBLE);
            return;
        }
        screenHint.setVisibility(View.GONE);

        double max = 1;
        for (Recorder.DailyScreen day : days) {
            max = Math.max(max, day.minutes);
        }
        for (int i = days.size() - 1; i >= 0; i--) {
            addScreenRow(days.get(i), i == days.size() - 1, max);
        }
    }

    private void addScreenRow(Recorder.DailyScreen day, boolean today, double max) {
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setPadding(0, Ui.dp(host, 6), 0, Ui.dp(host, 6));

        LinearLayout header = new LinearLayout(host);
        header.setGravity(Gravity.CENTER_VERTICAL);
        TextView label = Ui.text(host, dayLabel(day.dayStart, today),
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        header.addView(label, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView duration = Ui.text(host, formatDuration(day.minutes),
                com.google.android.material.R.style.TextAppearance_Material3_LabelLarge);
        duration.setTextColor(Ui.color(host,
                com.google.android.material.R.attr.colorOnSurfaceVariant));
        header.addView(duration);
        row.addView(header);

        LinearProgressIndicator bar = new LinearProgressIndicator(host);
        bar.setMax(1000);
        bar.setProgressCompat(
                (int) Math.min(1000, Math.round(day.minutes / max * 1000)), false);
        bar.setTrackThickness(Ui.dp(host, 6));
        bar.setTrackCornerRadius(Ui.dp(host, 3));
        bar.setIndicatorColor(Ui.color(host, android.R.attr.colorPrimary));
        bar.setTrackColor(
                Ui.color(host, com.google.android.material.R.attr.colorSecondaryContainer));
        LinearLayout.LayoutParams barParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        barParams.topMargin = Ui.dp(host, 4);
        row.addView(bar, barParams);

        screenRows.addView(row);
    }

    private void renderHealth(HealthReader.Snapshot snapshot) {
        if (!snapshot.sdkAvailable) {
            heartValue.setText("—");
            stepsValue.setText("—");
            sleepValue.setText("—");
            int status = HealthReader.sdkStatus(host);
            if (status == HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED) {
                healthHint.setText("未安装或需要更新 Health Connect。");
                healthHint.setVisibility(View.VISIBLE);
                healthButton.setText("安装 / 更新");
                healthButton.setVisibility(View.VISIBLE);
            } else {
                healthHint.setText("当前设备没有可用的 Health Connect。");
                healthHint.setVisibility(View.VISIBLE);
                healthButton.setVisibility(View.GONE);
            }
            return;
        }
        healthButton.setVisibility(View.VISIBLE);
        healthButton.setText(snapshot.anyPermission ? "管理健康数据授权" : "连接健康数据");
        if (!snapshot.anyPermission) {
            heartValue.setText("—");
            stepsValue.setText("—");
            sleepValue.setText("—");
            healthHint.setText("未授权读取心率、步数与睡眠。");
            healthHint.setVisibility(View.VISIBLE);
            return;
        }

        healthHint.setVisibility(snapshot.hasData() ? View.GONE : View.VISIBLE);
        if (!snapshot.hasData()) {
            healthHint.setText("Health Connect 中暂无健康数据。");
        }
        heartValue.setText(snapshot.heartBpm == null
                ? "—"
                : snapshot.heartBpm + " bpm · " + formatSampleTime(snapshot.heartAt));
        stepsValue.setText(snapshot.steps == null
                ? "—"
                : String.format(Locale.getDefault(), "%,d 步", snapshot.steps)
                        + " · " + formatSampleTime(snapshot.stepsAt));
        sleepValue.setText(snapshot.sleepMinutes == null
                ? "—"
                : formatDuration(snapshot.sleepMinutes)
                        + " · " + snapshot.sleepDate.format(
                        java.time.format.DateTimeFormatter.ofPattern("MM-dd"))
                        + " 夜");
    }

    private String formatSampleTime(Instant instant) {
        if (instant == null) {
            return "--";
        }
        ZoneId zone = ZoneId.systemDefault();
        LocalDate date = instant.atZone(zone).toLocalDate();
        String pattern = date.equals(LocalDate.now(zone)) ? "HH:mm" : "MM-dd HH:mm";
        return java.time.format.DateTimeFormatter.ofPattern(pattern)
                .format(instant.atZone(zone));
    }

    private String endpointSummary(UploadConfig.Endpoint endpoint) {
        String url = endpoint.url.trim();
        if (url.isEmpty()) {
            return "未设置地址";
        }
        String hostname = android.net.Uri.parse(url).getHost();
        return hostname == null || hostname.isEmpty() ? url : hostname;
    }

    private String dayLabel(long dayStart, boolean today) {
        String date = new SimpleDateFormat("MM-dd", Locale.getDefault())
                .format(new Date(dayStart));
        if (today) {
            return "今天 · " + date;
        }
        Calendar calendar = Calendar.getInstance();
        calendar.setTimeInMillis(dayStart);
        String[] week = {"周日", "周一", "周二", "周三", "周四", "周五", "周六"};
        return date + " " + week[calendar.get(Calendar.DAY_OF_WEEK) - 1];
    }

    private String formatDuration(double minutes) {
        int total = (int) Math.round(minutes);
        if (total < 60) {
            return total + " 分钟";
        }
        return total / 60 + " 小时 " + total % 60 + " 分";
    }
}
