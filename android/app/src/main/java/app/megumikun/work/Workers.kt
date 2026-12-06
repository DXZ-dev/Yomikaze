package app.megumikun.work

import android.Manifest
import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.work.*
import app.megumikun.App
import app.megumikun.MainActivity
import app.megumikun.R
import app.megumikun.data.*
import okhttp3.Request
import java.io.File
import java.util.concurrent.TimeUnit
import java.util.zip.ZipInputStream

object Workers {
    fun schedulePolling(ctx: Context) {
        val req = PeriodicWorkRequestBuilder<NotifyWorker>(15, TimeUnit.MINUTES)
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()).build()
        WorkManager.getInstance(ctx).enqueueUniquePeriodicWork("poll-new", ExistingPeriodicWorkPolicy.KEEP, req)
    }
    /** Revisa cada hora (y al activarla) qué capítulos conviene tener ya en el teléfono. */
    fun scheduleSmart(ctx: Context) {
        val c = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).setRequiresBatteryNotLow(true).setRequiresStorageNotLow(true).build()
        WorkManager.getInstance(ctx).enqueueUniquePeriodicWork("smart-sync", ExistingPeriodicWorkPolicy.KEEP, PeriodicWorkRequestBuilder<SmartWorker>(1, TimeUnit.HOURS).setConstraints(c).build())
    }
    fun smartNow(ctx: Context) = WorkManager.getInstance(ctx).enqueueUniqueWork("smart-now", ExistingWorkPolicy.REPLACE,
        OneTimeWorkRequestBuilder<SmartWorker>().setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()).build())

    fun download(ctx: Context, ids: List<Long>, wifiOnly: Boolean, unique: String? = null) {
        val req = OneTimeWorkRequestBuilder<DownloadWorker>()
            .setInputData(workDataOf("ids" to ids.toLongArray()))
            .setConstraints(Constraints.Builder().setRequiredNetworkType(if (wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED).build())
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, java.util.concurrent.TimeUnit.SECONDS)
            .setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST).build()
        if (unique != null) WorkManager.getInstance(ctx).enqueueUniqueWork(unique, ExistingWorkPolicy.KEEP, req) else WorkManager.getInstance(ctx).enqueue(req)
    }
    fun canNotify(ctx: Context) = android.os.Build.VERSION.SDK_INT < 33 || ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
}

/** Cada ~15 min pregunta al servidor por avisos nuevos y los muestra como notificaciones nativas. */
class NotifyWorker(ctx: Context, p: WorkerParameters) : CoroutineWorker(ctx, p) {
    @SuppressLint("MissingPermission")
    override suspend fun doWork(): Result {
        val app = applicationContext as App
        val net = app.net
        if (net.base.isEmpty()) return Result.success()
        val sp = applicationContext.getSharedPreferences("settings", Context.MODE_PRIVATE)
        if (!sp.getBoolean("notify", true)) return Result.success()
        return try {
            val r = net.get<NotifResp>("/notifications?state=new&limit=20")
            val seen = sp.getStringSet("notified", emptySet())!!.toMutableSet()
            val fresh = r.items.filter { "${it.id}:${it.updatedAt}" !in seen }
            if (fresh.isNotEmpty() && app.smart.autoNew) { // capítulos nuevos de tu biblioteca → directo al teléfono
                val wifi = app.getSharedPreferences("settings", Context.MODE_PRIVATE).getBoolean("wifiOnly", false)
                val ids = fresh.take(5).flatMap { n -> runCatching { net.get<ChaptersResp>("/manga/${n.mangaId}/chapters").chapters.sortedByDescending { it.number }.take(maxOf(1, n.count)).filter { !it.read && !app.offline.has(it.id) }.map { it.id } }.getOrDefault(emptyList()) }
                if (ids.isNotEmpty() && (app.smart.capMb == 0 || app.offline.totalBytes() < app.smart.capMb * 1_048_576L)) Workers.download(applicationContext, ids.take(20), wifi, unique = "auto-new")
            }
            if (fresh.isNotEmpty() && (app.smart.ids().isNotEmpty() || app.smart.allReading)) Workers.smartNow(applicationContext) // novedades → descarga inteligente al instante
            if (fresh.isNotEmpty() && Workers.canNotify(applicationContext)) {
                val nm = NotificationManagerCompat.from(applicationContext)
                fresh.take(8).forEach { n ->
                    val open = PendingIntent.getActivity(applicationContext, n.id.toInt(),
                        Intent(applicationContext, MainActivity::class.java).putExtra("manga", n.mangaId).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
                        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
                    val txt = if (n.count > 1) "${n.count} capítulos nuevos (${fmt(n.firstNumber)}–${fmt(n.lastNumber)})" else "Capítulo ${fmt(n.lastNumber)} disponible"
                    nm.notify(10_000 + n.id.toInt(), NotificationCompat.Builder(applicationContext, App.CH_NEW)
                        .setSmallIcon(R.drawable.ic_stat).setContentTitle(n.title).setContentText(txt + if (n.sourceName.isNotEmpty()) " · ${n.sourceName}" else "")
                        .setContentIntent(open).setAutoCancel(true).build())
                }
                if (fresh.size > 8) nm.notify(9_999, NotificationCompat.Builder(applicationContext, App.CH_NEW).setSmallIcon(R.drawable.ic_stat)
                    .setContentTitle("Yomikaze").setContentText("y ${fresh.size - 8} novedades más").setAutoCancel(true).build())
            }
            // el servidor publicó una APK más nueva: avisar una sola vez por versión
            Updater.check(net, applicationContext)?.let { rel ->
                if (sp.getInt("updNotified", 0) < rel.versionCode && Workers.canNotify(applicationContext)) {
                    val open = PendingIntent.getActivity(applicationContext, 1, Intent(applicationContext, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
                    NotificationManagerCompat.from(applicationContext).notify(9_000, NotificationCompat.Builder(applicationContext, App.CH_NEW).setSmallIcon(R.drawable.ic_stat)
                        .setContentTitle("Actualización de Yomikaze").setContentText("La versión ${rel.versionName} está lista. Ábrela para instalarla.").setContentIntent(open).setAutoCancel(true).build())
                    sp.edit().putInt("updNotified", rel.versionCode).apply()
                }
            }
            sp.edit().putStringSet("notified", (seen + fresh.map { "${it.id}:${it.updatedAt}" }).toList().takeLast(200).toSet()).apply()
            Result.success()
        } catch (e: ApiError) { if (e.status == 401) Result.success() else Result.retry() }
    }
    private fun fmt(d: Double) = if (d % 1.0 == 0.0) d.toLong().toString() else d.toString()
}

/** Descarga capítulos (CBZ del servidor) al almacenamiento de la app y los descomprime página a página. */
class DownloadWorker(ctx: Context, p: WorkerParameters) : CoroutineWorker(ctx, p) {
    private fun info(text: String, done: Int, total: Int) = NotificationCompat.Builder(applicationContext, App.CH_DL)
        .setSmallIcon(R.drawable.ic_stat).setContentTitle("Descargando al teléfono").setContentText(text).setOngoing(true)
        .setProgress(total, done, total == 0).build()
    override suspend fun getForegroundInfo() = ForegroundInfo(7, info("Preparando…", 0, 0), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)

    override suspend fun doWork(): Result {
        val app = applicationContext as App
        val ids = inputData.getLongArray("ids") ?: return Result.success()
        var failed = 0; val failedIds = mutableListOf<Long>()
        ids.forEachIndexed { i, id ->
            if (app.offline.has(id)) return@forEachIndexed
            var ok = false
            for (attempt in 1..3) { // reintenta con espera creciente si se corta la señal o el servidor falla un momento
                try {
                    setForeground(ForegroundInfo(7, info("Capítulo ${i + 1} de ${ids.size}" + if (attempt > 1) " (reintento $attempt)" else "", i, ids.size), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC))
                    fetch(app, id); ok = true; break
                } catch (e: kotlinx.coroutines.CancellationException) { app.offline.dir(id).deleteRecursively(); app.offline.progress.value = app.offline.progress.value - id; throw e
                } catch (e: Exception) {
                    app.offline.dir(id).deleteRecursively()
                    val permanent = e is ApiError && e.status in 400..499 && e.status != 408 && e.status != 429
                    if (permanent) break
                    kotlinx.coroutines.delay(attempt * 3000L)
                } finally { app.offline.progress.value = app.offline.progress.value - id }
            }
            if (!ok) { failed++; failedIds += id }
        }
        // si quedaron capítulos por red/servidor, WorkManager lo vuelve a intentar más tarde (los ya descargados se saltan)
        if (failedIds.isNotEmpty() && runAttemptCount < 4) return Result.retry()
        if (Workers.canNotify(applicationContext)) NotificationManagerCompat.from(applicationContext).notify(8, NotificationCompat.Builder(applicationContext, App.CH_DL)
            .setSmallIcon(R.drawable.ic_stat).setContentTitle("Descargas terminadas")
            .setContentText(if (failed == 0) "${ids.size} capítulo(s) listos para leer sin conexión" else "${ids.size - failed} listos, $failed con error").setAutoCancel(true).build())
        return Result.success()
    }

    private suspend fun fetch(app: App, id: Long) {
        val net = app.net
        val ci = net.get<ChapterInfo>("/chapters/$id")
        val dir = app.offline.dir(id).apply { deleteRecursively(); mkdirs() }
        app.offline.progress.value = app.offline.progress.value + (id to 0f)
        val req = Request.Builder().url("${net.base}/api/chapters/$id/cbz").build()
        var n = 0; var bytes = 0L
        net.client.newCall(req).execute().use { r ->
            if (!r.isSuccessful) throw ApiError("Error ${r.code}", r.code)
            ZipInputStream(r.body!!.byteStream()).use { z ->
                var e = z.nextEntry
                while (e != null) {
                    if (!e.isDirectory && e.name.substringAfterLast('.').lowercase() in setOf("jpg", "jpeg", "png", "webp", "gif", "avif")) {
                        val f = File(dir, "p%04d.%s".format(n++, e.name.substringAfterLast('.').lowercase()))
                        f.outputStream().use { o -> bytes += z.copyTo(o) }
                        if (ci.count > 0) app.offline.progress.value = app.offline.progress.value + (id to (n.toFloat() / ci.count).coerceAtMost(1f))
                    }
                    e = z.nextEntry
                }
            }
        }
        if (n == 0) throw ApiError("El capítulo no tiene páginas", 0)
        runCatching { // portada para la biblioteca sin conexión
            val cf = app.offline.coverFile(ci.manga.id)
            if (!cf.exists()) net.client.newCall(Request.Builder().url(net.abs(ci.manga.cover)).build()).execute().use { c -> if (c.isSuccessful) cf.writeBytes(c.body!!.bytes()) }
        }
        app.offline.add(OfflineChapter(ci.manga, ci.chapter, n, bytes, System.currentTimeMillis()))
    }
}

/** Descargas inteligentes: para cada serie activada mantiene descargados los próximos N capítulos sin leer y borra los ya leídos. */
class SmartWorker(ctx: Context, p: WorkerParameters) : CoroutineWorker(ctx, p) {
    override suspend fun doWork(): Result {
        val app = applicationContext as App
        val net = app.net; val smart = app.smart
        if (net.base.isEmpty()) return Result.success()
        return try {
            val ids = smart.ids().toMutableSet()
            if (smart.allReading) ids += net.get<ListResp>("/library").items.filter { it.shelf == "reading" }.map { it.id }
            val wifi = app.getSharedPreferences("settings", Context.MODE_PRIVATE).getBoolean("wifiOnly", false)
            val want = mutableListOf<Long>()
            for (mid in ids) {
                val chs = net.get<ChaptersResp>("/manga/$mid/chapters").chapters.sortedBy { it.number }
                val firstUnread = chs.indexOfFirst { !it.read }
                if (firstUnread >= 0) want += chs.drop(firstUnread).take(smart.ahead).filter { !app.offline.has(it.id) }.map { it.id }
                if (smart.deleteRead) { // libera espacio: borra del teléfono lo ya leído
                    val read = chs.filter { it.read }.map { it.id }.toSet()
                    app.offline.items.value.filter { it.manga.id == mid && it.chapter.id in read }.forEach { app.offline.remove(it.chapter.id) }
                }
            }
            // respeta el límite de espacio
            val capped = if (smart.capMb > 0 && app.offline.totalBytes() > smart.capMb * 1_048_576L) emptyList() else want
            if (capped.isNotEmpty()) Workers.download(applicationContext, capped.take(30), wifi, unique = "smart-dl")
            Result.success()
        } catch (e: ApiError) { if (e.status == 401) Result.success() else Result.retry() }
    }
}
