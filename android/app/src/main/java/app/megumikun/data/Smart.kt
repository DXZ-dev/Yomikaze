package app.megumikun.data

import android.content.Context

/** Descargas inteligentes en el teléfono: mantiene los próximos capítulos sin leer ya descargados y limpia los leídos. */
class Smart(ctx: Context) {
    private val sp = ctx.getSharedPreferences("smart", Context.MODE_PRIVATE)
    fun enabled(mangaId: Long) = mangaId.toString() in sp.getStringSet("ids", emptySet())!!
    fun set(mangaId: Long, on: Boolean) { val s = sp.getStringSet("ids", emptySet())!!.toMutableSet(); if (on) s.add(mangaId.toString()) else s.remove(mangaId.toString()); sp.edit().putStringSet("ids", s).apply() }
    fun ids(): List<Long> = sp.getStringSet("ids", emptySet())!!.mapNotNull { it.toLongOrNull() }
    var ahead: Int get() = sp.getInt("ahead", 5); set(v) = sp.edit().putInt("ahead", v).apply()
    var deleteRead: Boolean get() = sp.getBoolean("deleteRead", true); set(v) = sp.edit().putBoolean("deleteRead", v).apply()
    var allReading: Boolean get() = sp.getBoolean("allReading", false); set(v) = sp.edit().putBoolean("allReading", v).apply()
    var autoNew: Boolean get() = sp.getBoolean("autoNew", false); set(v) = sp.edit().putBoolean("autoNew", v).apply()
    /** límite de espacio en MB (0 = sin límite) */
    var capMb: Int get() = sp.getInt("capMb", 2048); set(v) = sp.edit().putInt("capMb", v).apply()
}
