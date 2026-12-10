package com.kuriyona.statusneko;

import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Menu;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.Toast;

import androidx.activity.ComponentActivity;
import androidx.activity.result.ActivityResultLauncher;
import androidx.core.graphics.Insets;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowInsetsCompat;
import androidx.health.connect.client.HealthConnectClient;
import androidx.health.connect.client.PermissionController;

import com.google.android.material.bottomnavigation.BottomNavigationView;

import java.util.List;
import java.util.Set;

public class MainActivity extends ComponentActivity {

    private static final int PAGE_HOME = 1;
    private static final int PAGE_RECORDS = 2;
    private static final int PAGE_SETTINGS = 3;

    private final Handler handler = new Handler(Looper.getMainLooper());
    private FrameLayout container;
    private BottomNavigationView nav;
    private HomePage home;
    private RecordsPage records;
    private SettingsPage settings;
    private int currentPage = PAGE_HOME;

    private final ActivityResultLauncher<Set<String>> healthPermissionLauncher =
            registerForActivityResult(
                    PermissionController.createRequestPermissionResultContract(),
                    granted -> {
                        int count = 0;
                        for (String permission : HealthReader.PERMISSIONS) {
                            if (granted != null && granted.contains(permission)) {
                                count++;
                            }
                        }
                        toast(count == 0 ? "未授权健康数据" : "健康数据授权已更新");
                        if (home != null) {
                            home.onShow();
                        }
                    });

    private final Runnable liveTick = new Runnable() {
        @Override
        public void run() {
            if (currentPage == PAGE_HOME) {
                home.refreshLive();
            }
            handler.postDelayed(this, 1000);
        }
    };
    private final Runnable slowTick = new Runnable() {
        @Override
        public void run() {
            if (currentPage == PAGE_HOME) {
                home.refreshSlow();
            } else if (currentPage == PAGE_RECORDS) {
                records.onShow();
            }
            handler.postDelayed(this, 60000);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        Scheduler.cancelLegacyWork(this);
        setContentView(buildRoot());
    }

    @Override
    protected void onResume() {
        super.onResume();
        handler.removeCallbacks(liveTick);
        handler.removeCallbacks(slowTick);
        showPage(currentPage);
        handler.post(liveTick);
        handler.postDelayed(slowTick, 60000);
    }

    @Override
    protected void onPause() {
        super.onPause();
        handler.removeCallbacks(liveTick);
        handler.removeCallbacks(slowTick);
    }

    private ViewGroup buildRoot() {
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);

        container = new FrameLayout(this);
        root.addView(container, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        nav = new BottomNavigationView(this);
        Menu menu = nav.getMenu();
        menu.add(0, PAGE_HOME, 0, "首页").setIcon(R.drawable.ic_home);
        menu.add(0, PAGE_RECORDS, 1, "记录").setIcon(R.drawable.ic_records);
        menu.add(0, PAGE_SETTINGS, 2, "设置").setIcon(R.drawable.ic_settings);
        nav.setOnItemSelectedListener(item -> {
            showPage(item.getItemId());
            return true;
        });
        root.addView(nav, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        home = new HomePage(this);
        records = new RecordsPage(this);
        settings = new SettingsPage(this);
        container.addView(home.view(), matchParent());
        container.addView(records.view(), matchParent());
        container.addView(settings.view(), matchParent());
        nav.setSelectedItemId(PAGE_HOME);

        ViewCompat.setOnApplyWindowInsetsListener(root, (view, insets) -> {
            Insets bars = insets.getInsets(WindowInsetsCompat.Type.systemBars());
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom);
            return insets;
        });
        return root;
    }

    private FrameLayout.LayoutParams matchParent() {
        return new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT);
    }

    private void showPage(int page) {
        if (page != PAGE_HOME && page != PAGE_RECORDS && page != PAGE_SETTINGS) {
            page = PAGE_HOME;
        }
        currentPage = page;
        home.view().setVisibility(page == PAGE_HOME ? android.view.View.VISIBLE
                : android.view.View.GONE);
        records.view().setVisibility(page == PAGE_RECORDS ? android.view.View.VISIBLE
                : android.view.View.GONE);
        settings.view().setVisibility(page == PAGE_SETTINGS ? android.view.View.VISIBLE
                : android.view.View.GONE);
        if (page == PAGE_HOME) {
            home.onShow();
        } else if (page == PAGE_RECORDS) {
            records.onShow();
        } else {
            settings.onShow();
        }
    }

    void goToSettings() {
        nav.setSelectedItemId(PAGE_SETTINGS);
    }

    void onSettingsChanged() {
        home.onShow();
    }

    void uploadNow(String scope) {
        if (!validateUploadTargets()) {
            return;
        }
        startUpload(Uploader.MODE_MERGE, scope, Uploader.TRIGGER_MANUAL);
    }

    void overwriteNow() {
        if (!validateUploadTargets()) {
            return;
        }
        startUpload(Uploader.MODE_OVERWRITE, Uploader.SCOPE_SEVEN_DAYS,
                Uploader.TRIGGER_MANUAL);
    }

    private boolean validateUploadTargets() {
        List<UploadConfig.Endpoint> endpoints = UploadConfig.enabledEndpoints(this);
        if (endpoints.isEmpty()) {
            toast("请先在设置中配置并启用至少一个上传端点");
            return false;
        }
        for (UploadConfig.Endpoint endpoint : endpoints) {
            String url = endpoint.url.trim();
            if (!url.startsWith("http://") && !url.startsWith("https://")) {
                toast("上传地址需以 http:// 或 https:// 开头");
                return false;
            }
            if (endpoint.token.trim().isEmpty()) {
                toast("端点缺少 X-Auth-Token");
                return false;
            }
        }
        return true;
    }

    private void startUpload(String mode, String scope, String trigger) {
        toast("正在上传…");
        new Thread(() -> {
            Uploader.Result result = Uploader.upload(this, mode, scope, trigger);
            runOnUiThread(() -> {
                home.refreshUploadStatus();
                records.onShow();
                toast(result.ok ? "上传成功" : "上传失败：" + result.message);
            });
        }, "upload-now").start();
    }

    void requestHealthPermissions() {
        int status = HealthReader.sdkStatus(this);
        if (status == HealthConnectClient.SDK_UNAVAILABLE) {
            toast("当前设备不支持 Health Connect");
            return;
        }
        if (status == HealthConnectClient.SDK_UNAVAILABLE_PROVIDER_UPDATE_REQUIRED) {
            toast("请先安装或更新 Health Connect");
            openHealthConnectStore();
            return;
        }
        try {
            healthPermissionLauncher.launch(HealthReader.PERMISSIONS);
        } catch (RuntimeException e) {
            toast("无法打开健康数据授权");
        }
    }

    private void openHealthConnectStore() {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW,
                    Uri.parse("market://details?id=com.google.android.apps.healthdata")));
        } catch (ActivityNotFoundException e) {
            try {
                startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(
                        "https://play.google.com/store/apps/details"
                                + "?id=com.google.android.apps.healthdata")));
            } catch (ActivityNotFoundException ignored) {
                toast("未找到应用商店");
            }
        }
    }

    void toast(String message) {
        Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
    }
}
