package app.megumikun.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CloudOff
import androidx.compose.material.icons.filled.PhoneAndroid
import androidx.compose.material.icons.filled.Dns
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.megumikun.App
import app.megumikun.data.ApiError
import app.megumikun.data.Manga
import coil3.compose.AsyncImage
import java.io.File

sealed interface Ui<out T> {
    data object Loading : Ui<Nothing>
    data class Ok<T>(val v: T) : Ui<T>
    data class Err(val msg: String, val offline: Boolean) : Ui<Nothing>
}

class Loader<T>(val state: Ui<T>, val reload: () -> Unit)

@Composable
fun <T> rememberLoader(key: Any?, block: suspend () -> T): Loader<T> {
    var st by remember(key) { mutableStateOf<Ui<T>>(Ui.Loading) }
    var nonce by remember(key) { mutableIntStateOf(0) }
    LaunchedEffect(key, nonce) {
        if (st !is Ui.Ok) st = Ui.Loading
        st = try { Ui.Ok(block()) } catch (e: ApiError) { Ui.Err(e.message ?: "Error", e.offline) }
        catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) { Ui.Err(e.message ?: "Error", false) }
    }
    return Loader(st) { nonce++ }
}

/**
 * Como [rememberLoader], pero guarda la última respuesta en disco: al abrir la pantalla se muestra al instante lo
 * de la vez anterior y se refresca en segundo plano. Si la red falla y hay copia, se sigue mostrando la copia.
 */
@Composable
fun <T> rememberCachedLoader(key: String, ser: kotlinx.serialization.KSerializer<T>, block: suspend () -> T): Loader<T> {
    val app = App.inst
    val file = remember(key, app.net.base) { ApiCache.file(key, app.net.base) }
    var st by remember(key) { mutableStateOf<Ui<T>>(ApiCache.read(file, ser)?.let { Ui.Ok(it) } ?: Ui.Loading) }
    var nonce by remember(key) { mutableIntStateOf(0) }
    LaunchedEffect(key, nonce) {
        if (st !is Ui.Ok) st = Ui.Loading
        try {
            val v = block(); st = Ui.Ok(v); ApiCache.write(file, ser, v)
        } catch (e: kotlinx.coroutines.CancellationException) { throw e
        } catch (e: Exception) {
            if (st !is Ui.Ok) st = if (e is ApiError) Ui.Err(e.message ?: "Error", e.offline) else Ui.Err(e.message ?: "Error", false)
        }
    }
    return Loader(st) { nonce++ }
}

object ApiCache {
    private fun dir() = File(App.inst.filesDir, "apicache").apply { mkdirs() }
    fun file(key: String, base: String) = File(dir(), "${(base + "|" + key).hashCode().toUInt().toString(16)}.json")
    fun <T> read(f: File, ser: kotlinx.serialization.KSerializer<T>): T? =
        runCatching { if (f.exists()) App.inst.net.json.decodeFromString(ser, f.readText()) else null }.getOrNull()
    fun <T> write(f: File, ser: kotlinx.serialization.KSerializer<T>, v: T) {
        runCatching { f.writeText(App.inst.net.json.encodeToString(ser, v)) }
    }
    fun clear() { runCatching { dir().deleteRecursively() } }
}

@Composable
fun <T> Loader<T>.Show(loading: @Composable () -> Unit = { Centered { CircularProgressIndicator() } }, content: @Composable (T) -> Unit) {
    when (val s = state) {
        is Ui.Loading -> loading()
        is Ui.Err -> ErrorBox(s.msg, s.offline, reload)
        is Ui.Ok -> content(s.v)
    }
}

@Composable fun Centered(content: @Composable ColumnScope.() -> Unit) =
    Column(Modifier.fillMaxSize().padding(24.dp), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally, content = content)

@Composable
fun ErrorBox(msg: String, offline: Boolean, retry: () -> Unit) = Centered {
    Icon(Icons.Default.CloudOff, null, Modifier.size(48.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
    Spacer(Modifier.height(12.dp))
    Text(if (offline) "Sin conexión con el servidor" else "No se pudo cargar", style = MaterialTheme.typography.titleMedium)
    Text(msg, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(top = 4.dp))
    Spacer(Modifier.height(16.dp))
    FilledTonalButton(onClick = retry) { Text("Reintentar") }
}

@Composable
fun EmptyBox(title: String, text: String = "") = Centered {
    Text(title, style = MaterialTheme.typography.titleMedium)
    if (text.isNotEmpty()) Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(top = 6.dp))
}

/** Portada: archivo local si existe (sin conexión) o la URL del servidor. */
@Composable
fun Cover(m: Manga, modifier: Modifier = Modifier) = CoverImg(m.id, m.cover, modifier)

@Composable
fun CoverImg(id: Long, cover: String, modifier: Modifier = Modifier) {
    val app = App.inst
    val local = app.offline.coverFile(id)
    AsyncImage(model = if (local.exists()) local else app.net.abs(cover), contentDescription = null, contentScale = ContentScale.Crop,
        modifier = modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh))
}

@Composable
fun Poster(m: Manga, modifier: Modifier = Modifier, badge: String? = null, onClick: () -> Unit) {
    Column(modifier.clip(RoundedCornerShape(14.dp)).clickable(onClick = onClick)) {
        Box {
            Cover(m, Modifier.fillMaxWidth().aspectRatio(0.7f).clip(RoundedCornerShape(14.dp)))
            Box(Modifier.matchParentSize().background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xCC000000)), startY = 250f)))
            if (badge != null) Surface(Modifier.align(Alignment.TopStart).padding(6.dp), shape = RoundedCornerShape(8.dp), color = MaterialTheme.colorScheme.primary) {
                Text(badge, Modifier.padding(horizontal = 7.dp, vertical = 2.dp), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onPrimary)
            }
            Text(m.title, Modifier.align(Alignment.BottomStart).padding(8.dp), style = MaterialTheme.typography.labelLarge, color = Color.White, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        // sinopsis corta bajo el título (si la fuente la trae)
        val syn = m.description.trim().replace(Regex("\\s+"), " ")
        if (syn.isNotEmpty()) Text(syn, Modifier.padding(horizontal = 4.dp, vertical = 4.dp), style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp, lineHeight = 14.sp), color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
fun SectionTitle(text: String, action: String? = null, onAction: () -> Unit = {}) = Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
    Text(text, style = MaterialTheme.typography.titleLarge, modifier = Modifier.weight(1f))
    if (action != null) TextButton(onClick = onAction) { Text(action) }
}

@Composable
fun Tag(text: String, icon: androidx.compose.ui.graphics.vector.ImageVector? = null) = Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceContainerHighest) {
    Row(Modifier.padding(horizontal = 10.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        if (icon != null) { Icon(icon, null, Modifier.size(14.dp)); Spacer(Modifier.width(4.dp)) }
        Text(text, style = MaterialTheme.typography.labelMedium)
    }
}

fun fmtNum(d: Double) = if (d % 1.0 == 0.0) d.toLong().toString() else d.toString()
fun fmtBytes(b: Long): String = when { b >= 1L shl 30 -> "%.1f GB".format(b / 1073741824.0); b >= 1L shl 20 -> "%.0f MB".format(b / 1048576.0); else -> "${b / 1024} KB" }
val ServerIcon = Icons.Default.Dns
val PhoneIcon = Icons.Default.PhoneAndroid

/** Texto sin tildes, signos ni mayúsculas para comparar búsquedas sin importar cómo escriba el lector. */
fun normSearch(s: String): String = java.text.Normalizer.normalize(s.lowercase(), java.text.Normalizer.Form.NFD)
    .replace(Regex("\\p{M}+"), "").replace(Regex("[^\\p{L}\\p{N}]+"), " ").trim()
/** Todas las palabras escritas aparecen (como inicio de palabra o dentro, y también sin espacios: «onepiece»). */
fun searchMatches(title: String, query: String): Boolean {
    val q = normSearch(query); if (q.isEmpty()) return true
    val t = normSearch(title)
    return t.contains(q) || t.replace(" ", "").contains(q.replace(" ", "")) || q.split(" ").all { w -> t.contains(w) }
}
