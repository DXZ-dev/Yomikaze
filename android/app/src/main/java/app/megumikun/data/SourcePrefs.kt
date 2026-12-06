package app.megumikun.data

import android.content.Context

/** Fuentes activadas / favoritas, guardadas en el teléfono. Por defecto todas activas. */
class SourcePrefs(ctx: Context) {
    private val sp = ctx.getSharedPreferences("sources", Context.MODE_PRIVATE)
    private fun set(k: String) = sp.getStringSet(k, emptySet())!!
    fun enabled(id: String) = id !in set("off")
    fun fav(id: String) = id in set("fav")
    fun setEnabled(id: String, on: Boolean) = sp.edit().putStringSet("off", if (on) set("off") - id else set("off") + id).apply()
    fun setFav(id: String, on: Boolean) = sp.edit().putStringSet("fav", if (on) set("fav") + id else set("fav") - id).apply()
}
