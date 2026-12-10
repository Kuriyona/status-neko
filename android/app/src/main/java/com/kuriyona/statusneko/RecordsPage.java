package com.kuriyona.statusneko;

import android.graphics.Typeface;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import com.google.android.material.bottomsheet.BottomSheetDialog;
import com.google.android.material.button.MaterialButton;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.List;
import java.util.Locale;

/** 记录页：最多保留一天的每次上传，点开查看当时发送的内容。 */
final class RecordsPage {

    private final MainActivity host;
    private final ScrollView view;
    private final LinearLayout rows;
    private final TextView empty;
    private final TextView subtitle;
    private final SimpleDateFormat timeFormat =
            new SimpleDateFormat("HH:mm:ss", Locale.getDefault());

    RecordsPage(MainActivity host) {
        this.host = host;

        ScrollView scroll = new ScrollView(host);
        scroll.setFillViewport(true);
        LinearLayout root = new LinearLayout(host);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = Ui.dp(host, 20);
        root.setPadding(pad, pad, pad, Ui.dp(host, 32));
        scroll.addView(root);

        root.addView(Ui.text(host, "记录",
                com.google.android.material.R.style.TextAppearance_Material3_HeadlineMedium));
        subtitle = Ui.muted(host, "上传历史，最多保留一天",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        subtitle.setPadding(0, Ui.dp(host, 2), 0, Ui.dp(host, 16));
        root.addView(subtitle);

        LinearLayout content = Ui.card(host, root);
        rows = new LinearLayout(host);
        rows.setOrientation(LinearLayout.VERTICAL);
        content.addView(rows);

        empty = Ui.muted(host, "暂无上传记录。",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        empty.setPadding(0, Ui.dp(host, 12), 0, 0);
        content.addView(empty);

        LinearLayout actions = new LinearLayout(host);
        actions.setGravity(Gravity.END);
        MaterialButton clear = Ui.textButton(host, "清空");
        clear.setOnClickListener(v -> {
            UploadLogStore.clear(host);
            render();
            host.toast("已清空上传记录");
        });
        actions.addView(clear);
        content.addView(actions);

        this.view = scroll;
    }

    View view() {
        return view;
    }

    void onShow() {
        render();
    }

    private void render() {
        List<UploadLogStore.Entry> entries = UploadLogStore.all(host);
        rows.removeAllViews();
        if (entries.isEmpty()) {
            empty.setVisibility(View.VISIBLE);
            subtitle.setText("上传历史，最多保留一天");
            return;
        }
        empty.setVisibility(View.GONE);
        subtitle.setText("上传历史，最多保留一天 · 共 " + entries.size() + " 次");

        for (int i = 0; i < entries.size(); i++) {
            UploadLogStore.Entry entry = entries.get(i);
            rows.addView(entryRow(entry));
            if (i < entries.size() - 1) {
                rows.addView(Ui.divider(host), new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, Ui.dp(host, 1)));
            }
        }
    }

    private View entryRow(UploadLogStore.Entry entry) {
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setPadding(0, Ui.dp(host, 10), 0, Ui.dp(host, 10));
        row.setClickable(true);
        row.setFocusable(true);
        row.setOnClickListener(v -> showDetail(entry));

        LinearLayout header = new LinearLayout(host);
        header.setGravity(Gravity.CENTER_VERTICAL);

        TextView time = Ui.text(host, timeFormat.format(new Date(entry.time)),
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium);
        header.addView(time);

        TextView tags = Ui.muted(host,
                entry.triggerLabel() + " · " + entry.scopeLabel(),
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        tags.setPadding(Ui.dp(host, 12), 0, 0, 0);
        header.addView(tags, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView status = Ui.text(host, entry.ok ? "成功" : "失败",
                com.google.android.material.R.style.TextAppearance_Material3_LabelLarge);
        status.setTextColor(Ui.color(host, entry.ok
                ? androidx.appcompat.R.attr.colorPrimary
                : androidx.appcompat.R.attr.colorError));
        header.addView(status);
        row.addView(header);

        if (!entry.ok && !entry.message.isEmpty()) {
            TextView message = Ui.muted(host, entry.message,
                    com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
            message.setMaxLines(2);
            message.setEllipsize(TextUtils.TruncateAt.END);
            message.setPadding(0, Ui.dp(host, 2), 0, 0);
            row.addView(message);
        }
        return row;
    }

    private void showDetail(UploadLogStore.Entry entry) {
        BottomSheetDialog sheet = new BottomSheetDialog(host);
        LinearLayout body = new LinearLayout(host);
        body.setOrientation(LinearLayout.VERTICAL);
        int pad = Ui.dp(host, 20);
        body.setPadding(pad, Ui.dp(host, 16), pad, Ui.dp(host, 24));

        body.addView(Ui.text(host, timeFormat.format(new Date(entry.time))
                        + "  " + entry.triggerLabel() + " · " + entry.scopeLabel(),
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium));
        if (!entry.ok) {
            TextView message = Ui.muted(host, entry.message,
                    com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
            message.setPadding(0, Ui.dp(host, 4), 0, 0);
            body.addView(message);
        }

        TextView content = Ui.text(host,
                entry.body == null || entry.body.isEmpty()
                        ? "未生成请求内容。" : pretty(entry.body),
                com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
        content.setTypeface(Typeface.MONOSPACE);
        content.setTextIsSelectable(true);

        ScrollView scroll = new ScrollView(host);
        scroll.addView(content);
        LinearLayout.LayoutParams scrollParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, Ui.dp(host, 360));
        scrollParams.topMargin = Ui.dp(host, 12);
        body.addView(scroll, scrollParams);

        sheet.setContentView(body);
        sheet.show();
    }

    /** Light pretty printer: one level of indentation is enough for a quick look. */
    private String pretty(String json) {
        try {
            return new org.json.JSONObject(json).toString(2);
        } catch (org.json.JSONException e) {
            return json;
        }
    }
}
