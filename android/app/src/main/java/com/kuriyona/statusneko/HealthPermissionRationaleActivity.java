package com.kuriyona.statusneko;

import android.app.Activity;
import android.os.Bundle;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

/** Shown by Health Connect when the user asks why this app reads health data. */
public class HealthPermissionRationaleActivity extends Activity {

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = Ui.dp(this, 24);
        root.setPadding(pad, pad, pad, pad);
        scroll.addView(root);

        root.addView(Ui.text(this, "健康数据权限",
                com.google.android.material.R.style.TextAppearance_Material3_HeadlineSmall));
        TextView body = Ui.text(this,
                "Status Neko 通过 Health Connect 读取三项数据，用于本机展示，"
                        + "并在你启用上传后随状态一并发送到你配置的接口：\n\n"
                        + "· 心率：展示最新一次测量值\n"
                        + "· 步数：展示今日累计步数\n"
                        + "· 睡眠：展示最近一天可获取到的睡眠时长\n\n"
                        + "这些数据只保存在你的设备与服务端，"
                        + "应用不会用于广告或分享给第三方。"
                        + "你可以随时在 Health Connect 中撤销授权。",
                com.google.android.material.R.style.TextAppearance_Material3_BodyLarge);
        body.setPadding(0, Ui.dp(this, 12), 0, 0);
        body.setLineSpacing(0, 1.2f);
        root.addView(body);

        setContentView(scroll);
    }
}
