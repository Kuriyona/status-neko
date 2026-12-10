import java.util.Properties

plugins {
    id("com.android.application")
}

val keystorePropertiesFile = rootProject.file("keystore.properties")
val keystoreProperties = Properties().apply {
    if (keystorePropertiesFile.exists()) {
        keystorePropertiesFile.inputStream().use { load(it) }
    }
}

android {
    namespace = "com.kuriyona.statusneko"
    compileSdk = 37

    defaultConfig {
        applicationId = "com.kuriyona.statusneko"
        minSdk = 26
        targetSdk = 37
        versionCode = 4
        versionName = "0.4.0"
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    signingConfigs {
        if (keystorePropertiesFile.exists()) {
            create("release") {
                storeFile = rootProject.file(keystoreProperties.getProperty("storeFile"))
                storePassword = keystoreProperties.getProperty("storePassword")
                keyAlias = keystoreProperties.getProperty("keyAlias")
                keyPassword = keystoreProperties.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = signingConfigs.findByName("release")
        }
    }
}

val androidVersionName = android.defaultConfig.versionName ?: "0.0.0"
val distDir = rootProject.projectDir.parentFile.resolve("build/android")
val checkReleaseSigning = tasks.register("checkReleaseSigning") {
    group = "distribution"
    description = "确认本地签名配置存在"
    doLast {
        if (!keystorePropertiesFile.exists()) {
            throw GradleException(
                "缺少 android/keystore.properties：请按 android/README.md 生成签名材料后再构建 release"
            )
        }
    }
}

tasks.register<Copy>("distRelease") {
    group = "distribution"
    description = "构建签名的 release APK 并复制到仓库 build/android/"
    dependsOn(checkReleaseSigning, "assembleRelease")
    from(layout.buildDirectory.dir("outputs/apk/release"))
    include("*.apk")
    into(distDir)
    rename { "status-neko-$androidVersionName-release.apk" }
}

// 确保签名检查先于 release 构建执行
tasks.matching { it.name == "assembleRelease" }.configureEach {
    mustRunAfter(checkReleaseSigning)
}

dependencies {
    implementation("androidx.activity:activity:1.10.1")
    implementation("androidx.health.connect:connect-client:1.1.0")
    implementation("androidx.window:window-core:1.5.1")
    implementation("androidx.work:work-runtime:2.12.0")
    implementation("com.google.android.material:material:1.13.0")
}
