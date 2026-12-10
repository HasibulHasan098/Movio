# Native bridges are found by name from C / Go: keep them exactly as they are.
-keep class go.** { *; }
-keep class app.movio.core.** { *; }
-keep class com.dokar.quickjs.** { *; }
-keepclasseswithmembernames class * { native <methods>; }
-dontwarn **
