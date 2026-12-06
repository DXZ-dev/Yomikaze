package app.megumikun

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import app.megumikun.data.Net
import app.megumikun.data.Offline
import app.megumikun.work.Workers
import kotlinx.serialization.json.put
import coil3.ImageLoader
import coil3.PlatformContext
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory

class App : Application(), SingletonImageLoader.Factory {
    lateinit var net: Net
    lateinit var offline: Offline
    lateinit var smart: app.megumikun.data.Smart
    override fun onCreate() {
        super.onCreate()
        inst = this
        net = Net(this)
        offline = Offline(this)
        smart = app.megumikun.data.Smart(this)
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CH_NEW, "Capítulos nuevos", NotificationManager.IMPORTANCE_DEFAULT).apply { description = "Avisos de capítulos nuevos de tu biblioteca" })
        nm.createNotificationChannel(NotificationChannel(CH_DL, "Descargas", NotificationManager.IMPORTANCE_LOW).apply { description = "Progreso de las descargas al teléfono" })
        // guarda el informe si la app se cierra por un error; se envía al servidor la próxima vez que se abra
        val prev = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { t, e ->
            runCatching { java.io.File(filesDir, "crash.txt").writeText(android.util.Log.getStackTraceString(e).take(30_000)) }
            prev?.uncaughtException(t, e)
        }
        Workers.schedulePolling(this)
        Workers.scheduleSmart(this)
    }
    /** Envía (y borra) el informe del último cierre inesperado, si lo hay. */
    suspend fun sendPendingCrash() {
        val f = java.io.File(filesDir, "crash.txt")
        if (!f.exists()) return
        runCatching {
            net.send("POST", "/app/crash", kotlinx.serialization.json.buildJsonObject {
                put("version", app.megumikun.data.Updater.installedName(this@App))
                put("device", "${android.os.Build.MANUFACTURER} ${android.os.Build.MODEL}, Android ${android.os.Build.VERSION.RELEASE}")
                put("trace", f.readText())
            })
            f.delete()
        }
    }
    override fun newImageLoader(context: PlatformContext): ImageLoader =
        ImageLoader.Builder(context).components { add(OkHttpNetworkFetcherFactory(callFactory = { net.client })) }.build()
    companion object {
        lateinit var inst: App
        const val CH_NEW = "new_chapters"
        const val CH_DL = "downloads"
    }
}
