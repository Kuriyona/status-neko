package com.kuriyona.statusneko;

import android.text.InputType;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.RadioButton;
import android.widget.RadioGroup;
import android.widget.ScrollView;
import android.widget.TextView;

import com.google.android.material.bottomsheet.BottomSheetDialog;
import com.google.android.material.button.MaterialButton;

import java.util.List;

/** 设置页：上传端点与自动上传间隔。 */
final class SettingsPage {

    private final MainActivity host;
    private final ScrollView view;
    private final LinearLayout endpointList;
    private final EditText customName;
    private final EditText interval;
    private final RadioGroup deviceClassGroup;
    private final RadioButton deviceClassAuto;
    private final RadioButton deviceClassPhone;
    private final RadioButton deviceClassTablet;
    private boolean syncingDeviceClass;
    private List<UploadConfig.Endpoint> endpoints;

    SettingsPage(MainActivity host) {
        this.host = host;

        ScrollView scroll = new ScrollView(host);
        scroll.setFillViewport(true);
        LinearLayout root = new LinearLayout(host);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = Ui.dp(host, 20);
        root.setPadding(pad, pad, pad, Ui.dp(host, 32));
        scroll.addView(root);

        root.addView(Ui.text(host, "设置",
                com.google.android.material.R.style.TextAppearance_Material3_HeadlineMedium));
        TextView subtitle = Ui.muted(host, "端点与自动上传间隔",
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        subtitle.setPadding(0, Ui.dp(host, 2), 0, Ui.dp(host, 16));
        root.addView(subtitle);

        LinearLayout endpointCard = Ui.card(host, root);
        Ui.sectionTitle(host, endpointCard, "上传端点", "启用状态在首页切换");

        endpointList = new LinearLayout(host);
        endpointList.setOrientation(LinearLayout.VERTICAL);
        endpointCard.addView(endpointList);

        MaterialButton add = Ui.textButton(host, "＋ 新增端点");
        add.setOnClickListener(v -> addEndpoint());
        endpointCard.addView(add);

        customName = Ui.input(host, endpointCard, "自定义设备名（可选）",
                UploadConfig.customName(host), InputType.TYPE_CLASS_TEXT);
        MaterialButton saveName = new MaterialButton(host);
        saveName.setText("保存设备名");
        saveName.setOnClickListener(v -> {
            UploadConfig.setCustomName(host, customName.getText().toString());
            host.toast("已保存设备名");
            host.onSettingsChanged();
        });
        endpointCard.addView(saveName, Ui.topSpacing(host));

        TextView classLabel = Ui.text(host, "设备类别",
                com.google.android.material.R.style.TextAppearance_Material3_BodyLarge);
        classLabel.setPadding(0, Ui.dp(host, 16), 0, 0);
        endpointCard.addView(classLabel);
        TextView classHint = Ui.muted(host, "自动：按窗口大小类判断，Medium 及以上为平板",
                com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
        classHint.setPadding(0, Ui.dp(host, 2), 0, Ui.dp(host, 4));
        endpointCard.addView(classHint);

        deviceClassAuto = new RadioButton(host);
        deviceClassAuto.setText("自动");
        deviceClassAuto.setId(View.generateViewId());
        deviceClassPhone = new RadioButton(host);
        deviceClassPhone.setText("手机");
        deviceClassPhone.setId(View.generateViewId());
        deviceClassTablet = new RadioButton(host);
        deviceClassTablet.setText("平板");
        deviceClassTablet.setId(View.generateViewId());

        deviceClassGroup = new RadioGroup(host);
        deviceClassGroup.setOrientation(RadioGroup.HORIZONTAL);
        deviceClassGroup.addView(deviceClassAuto);
        deviceClassGroup.addView(deviceClassPhone);
        deviceClassGroup.addView(deviceClassTablet);
        deviceClassGroup.setOnCheckedChangeListener((group, checkedId) -> {
            if (syncingDeviceClass) {
                return;
            }
            String value = "auto";
            if (checkedId == deviceClassPhone.getId()) {
                value = "phone";
            } else if (checkedId == deviceClassTablet.getId()) {
                value = "tablet";
            }
            UploadConfig.setDeviceClass(host, value);
            host.onSettingsChanged();
        });
        endpointCard.addView(deviceClassGroup);

        LinearLayout intervalCard = Ui.card(host, root);
        Ui.sectionTitle(host, intervalCard, "上传间隔",
                "自动上传的最小间隔受 WorkManager 限制，最短 15 分钟");
        interval = Ui.input(host, intervalCard, "间隔（分钟）",
                String.valueOf(UploadConfig.intervalMinutes(host)),
                InputType.TYPE_CLASS_NUMBER);
        MaterialButton saveInterval = new MaterialButton(host);
        saveInterval.setText("保存间隔");
        saveInterval.setOnClickListener(v -> saveInterval());
        intervalCard.addView(saveInterval, Ui.topSpacing(host));

        this.view = scroll;
    }

    View view() {
        return view;
    }

    void onShow() {
        endpoints = UploadConfig.endpoints(host);
        renderEndpoints();
        customName.setText(UploadConfig.customName(host));
        interval.setText(String.valueOf(UploadConfig.intervalMinutes(host)));
        syncingDeviceClass = true;
        String deviceClass = UploadConfig.deviceClass(host);
        if ("phone".equals(deviceClass)) {
            deviceClassPhone.setChecked(true);
        } else if ("tablet".equals(deviceClass)) {
            deviceClassTablet.setChecked(true);
        } else {
            deviceClassAuto.setChecked(true);
        }
        syncingDeviceClass = false;
    }

    private void renderEndpoints() {
        endpointList.removeAllViews();
        for (int i = 0; i < endpoints.size(); i++) {
            endpointList.addView(endpointRow(i));
            if (i < endpoints.size() - 1) {
                endpointList.addView(Ui.divider(host), new LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT, Ui.dp(host, 1)));
            }
        }
    }

    private View endpointRow(final int index) {
        UploadConfig.Endpoint endpoint = endpoints.get(index);
        LinearLayout row = new LinearLayout(host);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(0, Ui.dp(host, 6), 0, Ui.dp(host, 6));

        LinearLayout summary = new LinearLayout(host);
        summary.setOrientation(LinearLayout.VERTICAL);
        TextView url = Ui.text(host, summary(endpoint),
                com.google.android.material.R.style.TextAppearance_Material3_BodyMedium);
        url.setMaxLines(1);
        url.setEllipsize(TextUtils.TruncateAt.END);
        summary.addView(url);
        TextView state = Ui.muted(host, endpoint.enabled ? "已启用" : "已停用",
                com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
        summary.addView(state);
        row.addView(summary, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        MaterialButton edit = Ui.textButton(host, "编辑");
        edit.setOnClickListener(v -> editEndpoint(index));
        row.addView(edit);
        return row;
    }

    private String summary(UploadConfig.Endpoint endpoint) {
        String url = endpoint.url.trim();
        if (url.isEmpty()) {
            return "未设置地址";
        }
        String hostname = android.net.Uri.parse(url).getHost();
        return hostname == null || hostname.isEmpty() ? url : hostname;
    }

    private void addEndpoint() {
        endpoints.add(new UploadConfig.Endpoint());
        UploadConfig.saveEndpoints(host, endpoints);
        renderEndpoints();
        editEndpoint(endpoints.size() - 1);
    }

    private void editEndpoint(final int index) {
        if (index < 0 || index >= endpoints.size()) {
            return;
        }
        final UploadConfig.Endpoint endpoint = endpoints.get(index);
        BottomSheetDialog sheet = new BottomSheetDialog(host);
        LinearLayout body = new LinearLayout(host);
        body.setOrientation(LinearLayout.VERTICAL);
        int pad = Ui.dp(host, 20);
        body.setPadding(pad, Ui.dp(host, 16), pad, Ui.dp(host, 24));

        body.addView(Ui.text(host, "端点 " + (index + 1),
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium));
        TextView hint = Ui.muted(host, "启用状态在首页切换",
                com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
        hint.setPadding(0, Ui.dp(host, 2), 0, Ui.dp(host, 4));
        body.addView(hint);

        EditText url = Ui.input(host, body, "上传地址", endpoint.url,
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        EditText token = Ui.input(host, body, "X-Auth-Token", endpoint.token,
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);

        LinearLayout actions = new LinearLayout(host);
        actions.setGravity(Gravity.CENTER_VERTICAL);
        MaterialButton delete = Ui.outlined(host, "删除端点");
        delete.setOnClickListener(v -> {
            removeEndpoint(index);
            sheet.dismiss();
        });
        actions.addView(delete);
        actions.addView(new View(host), new LinearLayout.LayoutParams(0, Ui.dp(host, 1), 1f));
        MaterialButton done = new MaterialButton(host);
        done.setText("完成");
        done.setOnClickListener(v -> {
            endpoint.url = url.getText().toString().trim();
            endpoint.token = token.getText().toString().trim();
            UploadConfig.saveEndpoints(host, endpoints);
            renderEndpoints();
            host.onSettingsChanged();
            sheet.dismiss();
        });
        actions.addView(done);
        LinearLayout.LayoutParams actionParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        actionParams.topMargin = Ui.dp(host, 16);
        body.addView(actions, actionParams);

        sheet.setContentView(body);
        sheet.show();
        url.requestFocus();
    }

    private void removeEndpoint(int index) {
        if (index < 0 || index >= endpoints.size()) {
            return;
        }
        if (endpoints.size() <= 1) {
            endpoints.set(0, new UploadConfig.Endpoint());
            host.toast("端点已清空");
        } else {
            endpoints.remove(index);
            host.toast("端点已删除");
        }
        UploadConfig.saveEndpoints(host, endpoints);
        renderEndpoints();
        host.onSettingsChanged();
    }

    private void saveInterval() {
        int minutes;
        try {
            minutes = Integer.parseInt(interval.getText().toString().trim());
        } catch (NumberFormatException e) {
            host.toast("请输入 " + UploadConfig.MIN_INTERVAL_MINUTES + "–"
                    + UploadConfig.MAX_INTERVAL_MINUTES + " 之间的分钟数");
            return;
        }
        if (minutes < UploadConfig.MIN_INTERVAL_MINUTES
                || minutes > UploadConfig.MAX_INTERVAL_MINUTES) {
            host.toast("请输入 " + UploadConfig.MIN_INTERVAL_MINUTES + "–"
                    + UploadConfig.MAX_INTERVAL_MINUTES + " 之间的分钟数");
            return;
        }
        UploadConfig.setIntervalMinutes(host, minutes);
        Scheduler.rescheduleUpload(host);
        interval.setText(String.valueOf(UploadConfig.intervalMinutes(host)));
        host.toast("已保存上传间隔");
        host.onSettingsChanged();
    }
}
