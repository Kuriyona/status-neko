package com.kuriyona.statusneko;

import android.app.Activity;
import android.content.Intent;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import com.google.android.material.button.MaterialButton;
import com.google.android.material.card.MaterialCardView;
import com.google.android.material.color.MaterialColors;
import com.google.android.material.materialswitch.MaterialSwitch;
import com.google.android.material.progressindicator.LinearProgressIndicator;

import java.text.SimpleDateFormat;
import java.util.Calendar;
import java.util.Date;
import java.util.List;
import java.util.Locale;

public class MainActivity extends Activity {

    private TextView batteryValue;
    private TextView networkValue;
    private TextView lastUpdated;
    private LinearLayout screenRows;
    private TextView screenHint;
    private MaterialButton grantScreenButton;
    private LinearLayout historyRows;
    private TextView historyEmpty;
    private final SimpleDateFormat timeFormat =
            new SimpleDateFormat("HH:mm:ss", Locale.getDefault());

    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Runnable liveTick = new Runnable() {
        @Override
        public void run() {
            refreshLive();
            handler.postDelayed(this, 2000);
        }
    };
    private final Runnable screenTick = new Runnable() {
        @Override
        public void run() {
            refreshScreenTime();
            refreshHistory();
            handler.postDelayed(this, 60000);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(buildUi());
    }

    @Override
    protected void onResume() {
        super.onResume();
        handler.removeCallbacks(liveTick);
        handler.removeCallbacks(screenTick);
        refreshLive();
        refreshHistory();
        refreshScreenTime();
        handler.postDelayed(liveTick, 2000);
        handler.postDelayed(screenTick, 60000);
    }

    @Override
    protected void onPause() {
        super.onPause();
        handler.removeCallbacks(liveTick);
        handler.removeCallbacks(screenTick);
    }

    private View buildUi() {
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = dp(20);
        root.setPadding(pad, pad, pad, pad);
        scroll.addView(root);

        TextView title = styled("Status Neko",
                com.google.android.material.R.style.TextAppearance_Material3_HeadlineMedium);
        root.addView(title);

        TextView subtitle = styled("电量 · 网络 · 最近一周屏幕时间",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        subtitle.setTextColor(color(com.google.android.material.R.attr.colorOnSurfaceVariant));
        subtitle.setPadding(0, dp(2), 0, dp(16));
        root.addView(subtitle);

        buildLiveCard(root);
        buildScreenCard(root);
        buildAutoCard(root);
        buildHistoryCard(root);
        return scroll;
    }

    private void buildLiveCard(LinearLayout root) {
        LinearLayout content = newCard(root);
        sectionTitle(content, "实时数据", null);

        batteryValue = addValueRow(content, "电量");
        networkValue = addValueRow(content, "网络");

        lastUpdated = styled("更新于 --:--:--",
                com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
        lastUpdated.setTextColor(color(com.google.android.material.R.attr.colorOnSurfaceVariant));
        lastUpdated.setPadding(0, dp(4), 0, dp(12));
        content.addView(lastUpdated);

        LinearLayout buttonRow = new LinearLayout(this);
        buttonRow.setGravity(Gravity.END);
        MaterialButton record = new MaterialButton(this);
        record.setText("立即记录");
        record.setOnClickListener(v -> recordNow());
        buttonRow.addView(record);
        content.addView(buttonRow);
    }

    private void buildScreenCard(LinearLayout root) {
        LinearLayout content = newCard(root);
        sectionTitle(content, "最近 7 天屏幕时间", "仅设备亮屏总时长，不记录应用明细");

        screenRows = new LinearLayout(this);
        screenRows.setOrientation(LinearLayout.VERTICAL);
        content.addView(screenRows);

        screenHint = styled("", com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        screenHint.setTextColor(color(com.google.android.material.R.attr.colorOnSurfaceVariant));
        screenHint.setPadding(0, dp(8), 0, dp(8));
        screenHint.setVisibility(View.GONE);
        content.addView(screenHint);

        grantScreenButton = new MaterialButton(this);
        grantScreenButton.setText("授予屏幕使用权限");
        grantScreenButton.setVisibility(View.GONE);
        grantScreenButton.setOnClickListener(v -> startActivity(
                new Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)));
        content.addView(grantScreenButton);
    }

    private void buildAutoCard(LinearLayout root) {
        LinearLayout content = newCard(root);
        sectionTitle(content, "自动记录", "由 WorkManager 每 15 分钟执行一次");

        MaterialSwitch toggle = new MaterialSwitch(this);
        toggle.setText("每 15 分钟记录");
        toggle.setChecked(Scheduler.isEnabled(this));
        toggle.setOnCheckedChangeListener((buttonView, checked) -> {
            Scheduler.setEnabled(this, checked);
            toast(checked ? "已开启自动记录" : "已关闭自动记录");
        });
        content.addView(toggle);
    }

    private void buildHistoryCard(LinearLayout root) {
        LinearLayout content = newCard(root);

        LinearLayout header = new LinearLayout(this);
        header.setGravity(Gravity.CENTER_VERTICAL);
        TextView title = styled("历史记录",
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium);
        header.addView(title, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        MaterialButton clear = new MaterialButton(this, null,
                com.google.android.material.R.attr.materialButtonOutlinedStyle);
        clear.setText("清空");
        clear.setOnClickListener(v -> {
            LogStore.clear(this);
            refreshHistory();
            toast("已清除历史记录");
        });
        header.addView(clear);
        content.addView(header);

        historyRows = new LinearLayout(this);
        historyRows.setOrientation(LinearLayout.VERTICAL);
        content.addView(historyRows);

        historyEmpty = styled("暂无记录。开启自动记录后每 15 分钟生成一条。",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        historyEmpty.setTextColor(color(com.google.android.material.R.attr.colorOnSurfaceVariant));
        historyEmpty.setPadding(0, dp(12), 0, 0);
        content.addView(historyEmpty);
    }

    /** Card with surface-container background; returns its vertical content. */
    private LinearLayout newCard(LinearLayout root) {
        MaterialCardView card = new MaterialCardView(this);
        card.setCardBackgroundColor(
                color(com.google.android.material.R.attr.colorSurfaceContainerHigh));
        card.setRadius(dp(20));
        card.setCardElevation(0);
        card.setStrokeWidth(0);
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        params.bottomMargin = dp(12);
        root.addView(card, params);

        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        int pad = dp(16);
        content.setPadding(pad, pad, pad, pad);
        card.addView(content);
        return content;
    }

    private void sectionTitle(LinearLayout content, String title, String subtitle) {
        TextView titleView = styled(title,
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium);
        content.addView(titleView);
        if (subtitle != null) {
            TextView subtitleView = styled(subtitle,
                    com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
            subtitleView.setTextColor(
                    color(com.google.android.material.R.attr.colorOnSurfaceVariant));
            subtitleView.setPadding(0, dp(2), 0, dp(8));
            content.addView(subtitleView);
        }
    }

    private TextView addValueRow(LinearLayout parent, String label) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(0, dp(6), 0, dp(6));

        TextView name = styled(label,
                com.google.android.material.R.style.TextAppearance_Material3_BodyLarge);
        name.setTextColor(color(com.google.android.material.R.attr.colorOnSurfaceVariant));
        row.addView(name, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView value = styled("--",
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium);
        row.addView(value);
        parent.addView(row);
        return value;
    }

    private void refreshLive() {
        Recorder.Status status = Recorder.read(this);
        batteryValue.setText(status.batteryPercent >= 0
                ? status.batteryPercent + "%" + (status.charging ? " · 充电中" : "")
                : "未知");
        networkValue.setText(status.network);
        lastUpdated.setText("更新于 " + timeFormat.format(new Date()));
    }

    private void refreshScreenTime() {
        new Thread(() -> {
            boolean granted = Recorder.hasUsageAccess(this);
            List<Recorder.DailyScreen> days = granted
                    ? Recorder.weeklyScreenTime(this)
                    : null;
            runOnUiThread(() -> renderScreenTime(granted, days));
        }, "screen-time").start();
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
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setPadding(0, dp(6), 0, dp(6));

        LinearLayout header = new LinearLayout(this);
        header.setGravity(Gravity.CENTER_VERTICAL);
        TextView label = styled(dayLabel(day.dayStart, today),
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        header.addView(label, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView duration = styled(formatDuration(day.minutes),
                com.google.android.material.R.style.TextAppearance_Material3_LabelLarge);
        duration.setTextColor(color(com.google.android.material.R.attr.colorOnSurfaceVariant));
        header.addView(duration);
        row.addView(header);

        LinearProgressIndicator bar = new LinearProgressIndicator(this);
        bar.setMax(1000);
        bar.setProgressCompat(
                (int) Math.min(1000, Math.round(day.minutes / max * 1000)), false);
        bar.setTrackThickness(dp(6));
        bar.setTrackCornerRadius(dp(3));
        bar.setIndicatorColor(color(android.R.attr.colorPrimary));
        bar.setTrackColor(
                color(com.google.android.material.R.attr.colorSecondaryContainer));
        LinearLayout.LayoutParams barParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        barParams.topMargin = dp(4);
        row.addView(bar, barParams);

        screenRows.addView(row);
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

    private void refreshHistory() {
        List<LogStore.Entry> entries = LogStore.all(this);
        historyRows.removeAllViews();
        if (entries.isEmpty()) {
            historyEmpty.setVisibility(View.VISIBLE);
            return;
        }
        historyEmpty.setVisibility(View.GONE);

        int limit = Math.min(entries.size(), 50);
        for (int i = 0; i < limit; i++) {
            TextView row = styled(entries.get(i).format(),
                    com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
            row.setPadding(0, dp(8), 0, dp(8));
            historyRows.addView(row);
            if (i < limit - 1) {
                View divider = new View(this);
                divider.setBackgroundColor(
                        color(com.google.android.material.R.attr.colorOutlineVariant));
                historyRows.addView(divider, new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, dp(1)));
            }
        }
    }

    private void recordNow() {
        toast("正在记录…");
        new Thread(() -> {
            LogStore.Entry entry = Recorder.record(this);
            runOnUiThread(() -> {
                refreshLive();
                refreshHistory();
                toast("已记录：" + entry.network + " · "
                        + (entry.batteryPercent >= 0
                        ? entry.batteryPercent + "%" : "电量未知"));
            });
        }, "record-now").start();
    }

    private TextView styled(CharSequence text, int styleRes) {
        TextView view = new TextView(this, null, 0, styleRes);
        view.setText(text);
        return view;
    }

    private int color(int attr) {
        return MaterialColors.getColor(this, attr, 0);
    }

    private void toast(String message) {
        Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
    }

    private int dp(int value) {
        return Math.round(value * getResources().getDisplayMetrics().density);
    }
}
