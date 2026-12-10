package app.movio.android

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import app.movio.android.data.Downloads
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Keeps the process alive (with a notification) while films are being saved, and stops itself when nothing is left. */
class DownloadService : Service() {
    private val scope = CoroutineScope(Dispatchers.Default)
    private var job: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    private fun note(text: String, pct: Int = 0, known: Boolean = false, sub: String = ""): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= 26) nm.createNotificationChannel(NotificationChannel("dl", "Downloads", NotificationManager.IMPORTANCE_LOW))
        return Notification.Builder(this, "dl").setSmallIcon(android.R.drawable.stat_sys_download).setContentTitle("Movio").setContentText(text).setSubText(sub.ifEmpty { null }).setProgress(100, pct, !known).setOngoing(true).setOnlyAlertOnce(true).setShowWhen(false).build()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val n = note("Saving films…")
        if (Build.VERSION.SDK_INT >= 29) startForeground(7, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC) else startForeground(7, n)
        if (job?.isActive != true) job = scope.launch {
            while (true) {
                delay(1000)
                val a = Downloads.active()
                if (a.isEmpty()) { stopForeground(STOP_FOREGROUND_REMOVE); stopSelf(); return@launch }
                val first = a.first()
                val pct = (first.fraction * 100).toInt()
                fun mb(b: Long) = if (b >= 1073741824L) "%.2f GB".format(b / 1073741824.0) else "${b / 1048576} MB"
                val title = first.mini.name + if (first.season > 0) " S${first.season} E${first.episode}" else ""
                val text = title + " · " + mb(first.bytes) + (if (first.total > 0) " of " + mb(first.total) else "")
                val sub = if (a.size > 1) "+${a.size - 1} more" else if (first.total > 0) "$pct%" else ""
                getSystemService(NotificationManager::class.java).notify(7, note(text, pct, first.total > 0, sub))
            }
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() { job?.cancel(); super.onDestroy() }
}
