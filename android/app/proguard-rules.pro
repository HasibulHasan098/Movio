# Native bridges are found by name from C / Go: keep them exactly as they are.
-keep class go.** { *; }
-keep class app.movio.core.** { *; }
-keep class com.dokar.quickjs.** { *; }
-keepclasseswithmembernames class * { native <methods>; }
-dontwarn **

# Install on TV (Settings): the ADB client talks to the TV with reflection-free but protocol-heavy code; keep it whole
-keep class com.flyfishxu.kadb.** { *; }
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn java.awt.**
-dontwarn javax.swing.**
