package app.megumikun.data

import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import okhttp3.Request
import java.io.File
import java.security.MessageDigest

@Serializable data class Release(val available: Boolean = false, val versionCode: Int = 0, val versionName: String = "", val notes: String = "", val sha256: String = "", val size: Long = 0, val url: String = "")
@Serializable data class SyncResp(val now: Long = 0, val serverVersion: String = "", val notifications: NotifCounts = NotifCounts(), val apk: Release = Release())

/** Conexión servidor↔app: consulta la versión publicada y se actualiza sola (descarga, verifica SHA-256 e instala). */
object Updater {
    fun installedCode(ctx: Context): Int = ctx.packageManager.getPackageInfo(ctx.packageName, 0).let { if (android.os.Build.VERSION.SDK_INT >= 28) it.longVersionCode.toInt() else @Suppress("DEPRECATION") it.versionCode }
    fun installedName(ctx: Context): String = ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName ?: ""

    /** Devuelve la versión nueva si el servidor publica una mayor que la instalada. */
    suspend fun check(net: Net, ctx: Context): Release? = if (app.megumikun.Dist.PLAY) null else try {
        net.get<Release>("/app/version").takeIf { it.available && it.versionCode > installedCode(ctx) }
    } catch (e: Exception) { null }

    suspend fun downloadAndInstall(net: Net, ctx: Context, r: Release, progress: (Float) -> Unit): String? = withContext(Dispatchers.IO) {
        try {
            val dir = File(ctx.cacheDir, "updates").apply { deleteRecursively(); mkdirs() }
            val f = File(dir, "megumikun-${r.versionName}.apk")
            net.client.newCall(Request.Builder().url(net.abs(r.url)).build()).execute().use { resp ->
                if (!resp.isSuccessful) return@withContext "Error ${resp.code} al descargar"
                val total = resp.body!!.contentLength().takeIf { it > 0 } ?: r.size
                var done = 0L; val md = MessageDigest.getInstance("SHA-256")
                resp.body!!.byteStream().use { i -> f.outputStream().use { o -> val buf = ByteArray(64 * 1024); while (true) { val n = i.read(buf); if (n < 0) break; o.write(buf, 0, n); md.update(buf, 0, n); done += n; if (total > 0) progress(done.toFloat() / total) } } }
                val sum = md.digest().joinToString("") { "%02x".format(it) }
                if (r.sha256.isNotEmpty() && !sum.equals(r.sha256, true)) { f.delete(); return@withContext "La descarga está corrupta (SHA-256 no coincide)" }
            }
            val uri = FileProvider.getUriForFile(ctx, ctx.packageName + ".files", f)
            withContext(Dispatchers.Main) { ctx.startActivity(Intent(Intent.ACTION_VIEW).setDataAndType(uri, "application/vnd.android.package-archive").addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)) }
            null
        } catch (e: Exception) { e.message ?: "Error de descarga" }
    }
}
