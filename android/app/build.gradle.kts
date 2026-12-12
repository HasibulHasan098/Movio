plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "app.movio.android"
    compileSdk = 36
    defaultConfig {
        applicationId = "app.movio.android"
        minSdk = 26
        targetSdk = 35
        versionCode = 30306
        versionName = "3.3.6"
        ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a") } // 64-bit phones and 32-bit TVs both install from the one APK
    }
    buildTypes {
        release {
            isMinifyEnabled = true; isShrinkResources = true // R8 optimises the app: noticeably smoother than the debug build
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.getByName("debug")
        }
    }
    compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
    kotlinOptions { jvmTarget = "17" }
    buildFeatures { compose = true }
}

dependencies {
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.profileinstaller:profileinstaller:1.4.1") // installs the baseline profile on first run
    implementation("androidx.activity:activity-compose:1.11.0")
    implementation("androidx.compose.ui:ui:1.9.1")
    implementation("androidx.compose.foundation:foundation:1.9.1")
    implementation("androidx.compose.material3:material3:1.3.2")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.9.4")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.9.4")
    implementation("androidx.navigation:navigation-compose:2.9.5")
    implementation("io.coil-kt:coil-compose:2.7.0")
    implementation("io.github.kyant0:backdrop:1.0.6") // liquid glass (Settings > Appearance)
    implementation("com.github.HasibulHasan098:IconTreeKotlin:1.1.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("com.flyfishxu:kadb:2.1.1") // talks ADB to a TV over Wi-Fi: Settings > Install on TV
    implementation("io.github.dokar3:quickjs-kt:1.0.0-alpha13")
    implementation("androidx.media3:media3-exoplayer:1.8.0")
    implementation("androidx.media3:media3-exoplayer-hls:1.8.0")
    implementation("androidx.media3:media3-datasource-okhttp:1.8.0")
    implementation("androidx.media3:media3-ui:1.8.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
    implementation(files("libs/rankcore.aar")) // the desktop's own ranking code (internal/sources), built by android/gocore/build.ps1
}
