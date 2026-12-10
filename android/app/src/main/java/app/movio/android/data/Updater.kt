package app.movio.android.data

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.FileProvider
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.io.File
import java.util.concurrent.TimeUnit

/**
 * Updates (the desktop updater.go, for the APK): the latest GitHub release is compared with the installed version; when it is newer a card offers
 * "Update now", which downloads the APK with a progress bar and hands it to Android's installer.
 */
object Updater {
    private const val REPO = "HasibulHasan098/Movio"
    /** 0 none, 1 available, 2 downloading, 3 installing, 4 failed. */
    var stage by mutableIntStateOf(0); private set
    var tag by mutableStateOf(""); private set
    var pct by mutableIntStateOf(0); private set
    var err by mutableStateOf(""); private set
    private var apkUrl = ""
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var started = false

    private fun parts(v: String) = v.trim().removePrefix("v").split(".").map { p -> p.filter { it.isDigit() }.toIntOrNull() ?: 0 }
    fun newer(remote: String, local: String): Boolean {
        val r = parts(remote); val l = parts(local)
        for (i in 0 until maxOf(r.size, l.size)) { val a = r.getOrElse(i) { 0 }; val b = l.getOrElse(i) { 0 }; if (a != b) return a > b }
        return false
    }

    fun version(ctx: Context) = runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull().orEmpty()

    private val client = OkHttpClient.Builder().followRedirects(false).connectTimeout(15, TimeUnit.SECONDS).readTimeout(15, TimeUnit.SECONDS).build()

    /** Once at launch in the background (after a short wait so the first screen loads first). */
    fun autoCheck(ctx: Context) { if (started) return; started = true; scope.launch { delay(3000); check(ctx, null) } }

    /** Asks GitHub for the latest release. [say] gets the answer when the person asked for it (the Settings button). */
    fun check(ctx: Context, say: ((String) -> Unit)?) {
        scope.launch {
            val cur = version(ctx)
            // the releases page redirects to the newest tag; it has no hourly request limit like the API
            val t = runCatching {
                client.newCall(Request.Builder().url("https://github.com/$REPO/releases/latest").header("User-Agent", "Movio-updater").build()).execute().use { r ->
                    val loc = r.header("Location").orEmpty()
                    if (r.code !in 300..399 || !loc.contains("/releases/tag/")) { say?.invoke("Update check failed (HTTP ${r.code})"); return@launch }
                    loc.substringAfterLast("/")
                }
            }.getOrElse { say?.invoke("Couldn't reach GitHub. Check your connection."); return@launch }
            if (!newer(t, cur)) { say?.invoke("Movio $cur is up to date"); return@launch }
            val ver = t.removePrefix("v")
            // the APK's real name comes from the release's asset list; a predictable name is the fallback
            val asset = runCatching {
                val body = client.newBuilder().followRedirects(true).build().newCall(Request.Builder().url("https://api.github.com/repos/$REPO/releases/tags/$t").header("User-Agent", "Movio-updater").build()).execute().use { it.body?.string().orEmpty() }
                val a = JSONObject(body).optJSONArray("assets")
                (0 until (a?.length() ?: 0)).map { a!!.getJSONObject(it) }.firstOrNull { it.optString("name").endsWith(".apk", true) }?.optString("browser_download_url")
            }.getOrNull()
            apkUrl = asset?.takeIf { it.isNotBlank() } ?: "https://github.com/$REPO/releases/download/$t/Movio-$ver.apk"
            tag = ver; stage = 1; pct = 0; err = ""
            say?.invoke("Movio $ver is available")
        }
    }

    fun later() { if (stage == 1 || stage == 4) stage = 0 }

    fun start(ctx: Context) {
        if (stage != 1 && stage != 4) return
        // Android asks once for permission to install from this app
        if (!ctx.packageManager.canRequestPackageInstalls()) {
            runCatching { ctx.startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${ctx.packageName}")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
            err = "Allow Movio to install updates, then press Update now again."; stage = 4; return
        }
        stage = 2; pct = 0; err = ""
        scope.launch {
            try {
                val dir = File(ctx.cacheDir, "update").also { it.deleteRecursively(); it.mkdirs() }
                val f = File(dir, "Movio.apk")
                val c = client.newBuilder().followRedirects(true).readTimeout(60, TimeUnit.SECONDS).build()
                c.newCall(Request.Builder().url(apkUrl).header("User-Agent", "Movio-updater").build()).execute().use { r ->
                    if (!r.isSuccessful) throw IllegalStateException("download failed (HTTP ${r.code})")
                    val len = r.body!!.contentLength(); var got = 0L; var last = 0L
                    f.outputStream().use { out ->
                        val buf = ByteArray(128 * 1024); val src = r.body!!.byteStream()
                        while (true) {
                            val n = src.read(buf); if (n < 0) break
                            out.write(buf, 0, n); got += n
                            if (len > 0 && System.currentTimeMillis() - last > 150) { last = System.currentTimeMillis(); pct = (got * 100 / len).toInt() }
                        }
                    }
                    if (len > 0 && got != len) throw IllegalStateException("download incomplete")
                }
                stage = 3
                val uri = FileProvider.getUriForFile(ctx, "${ctx.packageName}.files", f)
                ctx.startActivity(Intent(Intent.ACTION_VIEW).setDataAndType(uri, "application/vnd.android.package-archive").addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK))
            } catch (e: Exception) { err = e.message ?: "Update failed"; stage = 4 }
        }
    }
}
