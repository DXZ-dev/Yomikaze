package app.megumikun.ui

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.clip
import kotlinx.coroutines.launch
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.navigation.NavHostController
import app.megumikun.App
import app.megumikun.data.*
import kotlinx.coroutines.delay
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import java.net.URLEncoder
import java.text.Normalizer

const val SERVER = "__server__"
const val ALL = "all"

private val STATUS = listOf("ongoing" to "En curso", "completed" to "Finalizado", "hiatus" to "En pausa", "cancelled" to "Cancelado")
/** Misma normalización de estado que usa el panel web. */
fun statusKey(st: String): String { val s = st.lowercase(); return when {
    Regex("ongoing|publishing$|releasing").containsMatchIn(s) -> "ongoing"; Regex("complet|finish").containsMatchIn(s) -> "completed"
    Regex("hiatus").containsMatchIn(s) -> "hiatus"; Regex("cancel|discontinu").containsMatchIn(s) -> "cancelled"; else -> "" } }
private fun norm(t: String) = Normalizer.normalize(t, Normalizer.Form.NFD).replace(Regex("\\p{M}"), "").lowercase()

object Prefs2 { val favs = mutableStateOf(listOf<String>()); val adult = mutableStateOf(false) }

@Composable
private fun Dd(label: String, value: String, options: List<Pair<String, String>>, onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        FilterChip(selected = value.isNotEmpty(), onClick = { open = true }, label = { Text(if (value.isEmpty()) label else "$label: ${options.firstOrNull { it.first == value }?.second ?: value}") },
            trailingIcon = { Icon(Icons.Default.ArrowDropDown, null, Modifier.size(18.dp)) })
        DropdownMenu(open, { open = false }) { options.forEach { (v, l) -> DropdownMenuItem(text = { Text(l) }, onClick = { onPick(v); open = false }) } }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ExploreScreen(nav: NavHostController) {
    val net = App.inst.net
    val scope = rememberCoroutineScope()
    val sources = rememberLoader("sources") { net.get<SourcesResp>("/sources?catalog=all").sources }
    LaunchedEffect(Unit) { runCatching { net.prefs().let { p -> Prefs2.favs.value = (p["favSources"] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.contentOrNull } ?: emptyList(); Prefs2.adult.value = (p["adultEnabled"] as? JsonPrimitive)?.booleanOrNull ?: false } } }
    val favs by Prefs2.favs
    val sp = remember { App.inst.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE) }
    var src by remember { mutableStateOf(sp.getString("exploreSrc", SERVER)!!) }
    var mode by remember { mutableStateOf("popular") }
    var query by remember { mutableStateOf("") }
    var applied by remember { mutableStateOf("") }
    var fStatus by remember { mutableStateOf("") }; var fGenre by remember { mutableStateOf("") }; var fZone by remember { mutableStateOf("") }
    var panel by remember { mutableStateOf(false) }
    var focused by remember { mutableStateOf(false) }
    val all = (sources.state as? Ui.Ok)?.v ?: emptyList()
    val cur = all.firstOrNull { it.id == src }
    fun pick(id: String) { src = id; sp.edit().putString("exploreSrc", id).apply(); fZone = ""; fStatus = ""; fGenre = ""; if (mode == "latest" && all.firstOrNull { it.id == id }?.latest == false) mode = "popular" }
    fun toggleFav(id: String) { val n = if (id in favs) favs - id else favs + id; Prefs2.favs.value = n; scope.launch { runCatching { net.savePrefs(mapOf("favSources" to JsonArray(n.map { JsonPrimitive(it) }))) } } }

    // lista cargada (compartida entre cuadrícula, filtros y sugerencias)
    var items by remember(src, mode, applied, fZone) { mutableStateOf<List<Manga>>(emptyList()) }
    var page by remember(src, mode, applied, fZone) { mutableIntStateOf(1) }
    var hasNext by remember(src, mode, applied, fZone) { mutableStateOf(false) }
    var loading by remember(src, mode, applied, fZone) { mutableStateOf(false) }
    var err by remember(src, mode, applied, fZone) { mutableStateOf<ApiError?>(null) }
    var failed by remember(src, mode, applied, fZone) { mutableStateOf<List<String>>(emptyList()) }
    var tick by remember { mutableIntStateOf(0) }
    fun path(kind: String, pg: Int, q: String = "") = (if (src == ALL) "/explore/$kind" else "/sources/${URLEncoder.encode(src, "UTF-8")}/$kind") + "?page=$pg" +
        (if (q.isNotEmpty()) "&q=" + URLEncoder.encode(q, "UTF-8") else "") + (if (src == ALL && fZone.isNotEmpty()) "&zone=$fZone" else "")
    LaunchedEffect(src, mode, applied, fZone, page, tick) {
        if (src == SERVER) return@LaunchedEffect
        loading = true; err = null
        try {
            val r = net.get<ListResp>(path(mode, page, if (mode == "search") applied else ""))
            items = (items + r.items).distinctBy { it.id }; hasNext = r.hasNext; failed = r.failed
        } catch (e: ApiError) { err = e }
        loading = false
    }
    // sugerencias de título mientras escribes (≥2 letras, con retardo), igual que el panel web
    var sugg by remember { mutableStateOf<List<Manga>>(emptyList()) }
    fun rank(list: List<Manga>, t: String): List<Manga> { val n = norm(t); fun r(m: Manga): Int { val x = norm(m.title); return if (x == n) 0 else if (x.startsWith(n)) 1 else if (x.contains(n)) 2 else 3 }
        return list.distinctBy { it.id }.filter { r(it) < 3 }.sortedBy { r(it) }.take(8) }
    LaunchedEffect(query, src, fZone) {
        val t = query.trim(); sugg = emptyList()
        if (t.length < 2 || src == SERVER) return@LaunchedEffect
        sugg = rank(items, t); delay(320)
        try { sugg = rank(items + net.get<ListResp>(path("search", 1, t)).items, t) } catch (_: Exception) {}
    }

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Text("Explorar", Modifier.padding(start = 20.dp, top = 12.dp), style = MaterialTheme.typography.headlineMedium)
        // fuentes: Servidor (descargado) primero, luego Todos, favoritas y la actual
        LazyRow(Modifier.padding(top = 8.dp), contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            item { FilterChip(selected = src == SERVER, onClick = { pick(SERVER) }, leadingIcon = { Icon(ServerIcon, null, Modifier.size(18.dp)) }, label = { Text("Servidor") }) }
            item { FilterChip(selected = src == ALL, onClick = { pick(ALL) }, label = { Text("Todos") }) }
            val chips = favs.mapNotNull { id -> all.firstOrNull { it.id == id } } + (cur?.takeIf { it.id !in favs && src != ALL }?.let { listOf(it) } ?: emptyList())
            items(chips, key = { it.id }) { s -> FilterChip(selected = src == s.id, onClick = { pick(s.id) }, leadingIcon = { SourceDot(s) }, label = { Text(s.name) }) }
            item { AssistChip(onClick = { panel = true }, label = { Text("Fuentes (${all.size})") }, leadingIcon = { Icon(Icons.Default.Explore, null, Modifier.size(18.dp)) }) }
            if (cur != null) item { FilterChip(selected = cur.id in favs, onClick = { toggleFav(cur.id) }, leadingIcon = { Icon(Icons.Default.Star, null, Modifier.size(18.dp)) }, label = { Text(if (cur.id in favs) "Favorita" else "Marcar favorita") }) }
        }
        // búsqueda con sugerencias
        Box(Modifier.padding(16.dp, 10.dp, 16.dp, 0.dp)) {
            Column {
                OutlinedTextField(query, { query = it }, placeholder = { Text(if (src == SERVER) "Buscar en el servidor" else if (src == ALL || cur == null) "Buscar manga o manhwa por título…" else "Buscar en ${cur.name}…") }, leadingIcon = { Icon(Icons.Default.Search, null) }, singleLine = true,
                    modifier = Modifier.fillMaxWidth().onFocusChanged { focused = it.isFocused }, shape = RoundedCornerShape(50), keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { applied = query.trim(); mode = if (applied.isEmpty()) "popular" else "search"; sugg = emptyList() }),
                    trailingIcon = { if (query.isNotEmpty()) IconButton(onClick = { query = ""; applied = ""; mode = "popular" }) { Icon(Icons.Default.Close, "Borrar") } })
                if (focused && sugg.isNotEmpty()) Card(Modifier.fillMaxWidth().padding(top = 4.dp), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerHigh)) {
                    sugg.forEach { m -> ListItem(modifier = Modifier.clickable { nav.navigate("manga/${m.id}") }, headlineContent = { Text(m.title, maxLines = 1) }, supportingContent = { if (m.sourceName.isNotEmpty()) Text(m.sourceName) },
                        colors = ListItemDefaults.colors(containerColor = androidx.compose.ui.graphics.Color.Transparent)) }
                }
            }
        }
        if (src != SERVER) {
            Row(Modifier.padding(horizontal = 16.dp, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(selected = mode == "popular", onClick = { mode = "popular"; query = ""; applied = "" }, label = { Text("Populares") })
                if (src == ALL || cur?.latest == true) FilterChip(selected = mode == "latest", onClick = { mode = "latest"; query = ""; applied = "" }, label = { Text("Recientes") })
                if (mode == "search") FilterChip(selected = true, onClick = {}, label = { Text("Resultados") })
            }
            // filtros: estado y género (sobre lo cargado) y zona (solo en «Todos», si +18 está activo)
            val genres = items.flatMap { it.genres }.groupingBy { it }.eachCount().entries.sortedWith(compareByDescending<Map.Entry<String, Int>> { it.value }.thenBy { it.key }).take(80)
            LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                item { Icon(Icons.Default.FilterList, null, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
                item { Dd("Estado", fStatus, listOf("" to "Todos") + STATUS) { fStatus = it } }
                item { Dd("Género", fGenre, listOf("" to "Todos") + genres.map { it.key to "${it.key} (${it.value})" }) { fGenre = it } }
                if (src == ALL && Prefs2.adult.value) item { Dd("Zona", fZone, listOf("" to "Normal y +18", "normal" to "Solo normal", "adult" to "Solo +18")) { fZone = it } }
                if (fStatus.isNotEmpty() || fGenre.isNotEmpty() || fZone.isNotEmpty()) item { TextButton(onClick = { fStatus = ""; fGenre = ""; fZone = "" }) { Text("Limpiar") } }
            }
        }
        if (src == SERVER) { ServerList(nav, applied.ifEmpty { query.trim() }); return@Column }
        val shown = items.filter { (fStatus.isEmpty() || statusKey(it.status) == fStatus) && (fGenre.isEmpty() || fGenre in it.genres) }
        when {
            items.isEmpty() && loading -> Centered { CircularProgressIndicator() }
            items.isEmpty() && err != null -> ErrorBox(err!!.message ?: "", err!!.offline) { tick++ }
            shown.isEmpty() -> EmptyBox(if (items.isNotEmpty()) "Nada coincide con los filtros" else "Sin resultados", if (items.isNotEmpty()) "Quita algún filtro o pulsa «Cargar más»." else "Prueba con otra búsqueda, otro idioma u otra fuente.")
            else -> PosterGrid(shown, nav, footer = {
                Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                    if (failed.isNotEmpty()) Text("No respondieron: " + failed.take(5).joinToString(", ") + if (failed.size > 5) "…" else "", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (loading) CircularProgressIndicator(Modifier.padding(16.dp)) else if (hasNext) OutlinedButton(onClick = { page++ }, Modifier.padding(8.dp)) { Text("Cargar más") }
                    err?.let { Text(it.message ?: "", color = MaterialTheme.colorScheme.error) }
                }
            }, badge = { m -> if (src == ALL && m.sourceName.isNotEmpty()) m.sourceName else null })
        }
    }
    if (panel) ModalBottomSheet(onDismissRequest = { panel = false }, containerColor = MaterialTheme.colorScheme.surfaceContainer) {
        var q by remember { mutableStateOf("") }
        OutlinedTextField(q, { q = it }, placeholder = { Text("Buscar fuente…") }, singleLine = true, leadingIcon = { Icon(Icons.Default.Search, null) }, modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp), shape = RoundedCornerShape(50))
        val list = all.filter { q.isBlank() || it.name.contains(q, true) }
        val fav = list.filter { it.id in favs }; val rest = list.filter { it.id !in favs }
        androidx.compose.foundation.lazy.LazyColumn(Modifier.heightIn(max = 520.dp), contentPadding = PaddingValues(bottom = 32.dp)) {
            if (fav.isNotEmpty()) item { Text("★ Favoritas", Modifier.padding(16.dp, 12.dp, 16.dp, 4.dp), color = Violet, style = MaterialTheme.typography.labelLarge) }
            items(fav, key = { "f" + it.id }) { SourceRow(it, true, src == it.id, { toggleFav(it.id) }) { pick(it.id); panel = false } }
            item { Text("Fuentes (${rest.size})", Modifier.padding(16.dp, 12.dp, 16.dp, 4.dp), color = Violet, style = MaterialTheme.typography.labelLarge) }
            items(rest, key = { "r" + it.id }) { SourceRow(it, false, src == it.id, { toggleFav(it.id) }) { pick(it.id); panel = false } }
        }
    }
}

@Composable
fun SourceDot(s: SourceInfo) {
    coil3.compose.AsyncImage(App.inst.net.abs("/api/sources/${s.id}/icon"), null, Modifier.size(18.dp).clip(RoundedCornerShape(4.dp)))
}

@Composable
private fun SourceRow(s: SourceInfo, fav: Boolean, active: Boolean, onFav: () -> Unit, onPick: () -> Unit) {
    ListItem(modifier = Modifier.clickable(onClick = onPick),
        colors = ListItemDefaults.colors(containerColor = if (active) MaterialTheme.colorScheme.primaryContainer.copy(alpha = .4f) else androidx.compose.ui.graphics.Color.Transparent),
        leadingContent = { coil3.compose.AsyncImage(App.inst.net.abs("/api/sources/${s.id}/icon"), null, Modifier.size(32.dp).clip(RoundedCornerShape(8.dp))) },
        headlineContent = { Text(s.name) },
        supportingContent = { Text(listOfNotNull(s.lang.uppercase().takeIf { it.isNotBlank() }, when (s.health) { "down" -> "no responde"; "slow" -> "lenta"; else -> null }, if (s.adult) "+18" else null).joinToString(" · ")) },
        trailingContent = { IconButton(onClick = onFav) { Icon(if (fav) Icons.Default.Star else Icons.Default.StarBorder, "Favorita", tint = if (fav) Pink else MaterialTheme.colorScheme.onSurfaceVariant) } })
}

@Composable
private fun ServerList(nav: NavHostController, q: String) {
    val net = App.inst.net
    val srv = rememberLoader("srv-list") { net.get<DownloadsResp>("/downloads") }
    when (val st = srv.state) {
        is Ui.Loading -> Centered { CircularProgressIndicator() }
        // el servidor no entrega su lista (caído o con error): se busca en todas las fuentes disponibles
        is Ui.Err -> AllSourcesFallback(nav, q, "No se pudo consultar lo descargado en el servidor (${st.msg}).")
        is Ui.Ok -> {
            val r = st.v
            val list = r.items.map { it.manga }.filter { it.title.contains(q, true) }
            if (list.isEmpty()) AllSourcesFallback(nav, q, if (q.isEmpty()) "El servidor aún no tiene mangas descargados." else "«$q» no está descargado en el servidor.")
            else {
                Text("${list.size} manga(s) descargados · ${fmtBytes(r.bytes)} en el servidor", Modifier.padding(horizontal = 16.dp, vertical = 4.dp), color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.labelMedium)
                PosterGrid(list, nav) { m -> r.items.firstOrNull { it.manga.id == m.id }?.chapters?.size?.let { "$it cap." } }
            }
        }
    }
}

/** Respaldo: si lo que buscas no está en el servidor (o este no responde), busca en TODAS las fuentes. */
@Composable
private fun AllSourcesFallback(nav: NavHostController, q: String, reason: String) {
    val net = App.inst.net
    val kind = if (q.isBlank()) "popular" else "search"
    val r = rememberLoader("fb$kind$q") { net.get<ListResp>("/explore/$kind?page=1" + if (q.isNotBlank()) "&q=" + java.net.URLEncoder.encode(q, "UTF-8") else "") }
    Column(Modifier.fillMaxSize()) {
        Surface(Modifier.fillMaxWidth().padding(16.dp, 8.dp), shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = .35f)) {
            Text("$reason Mostrando resultados de todas las fuentes disponibles.", Modifier.padding(12.dp), style = MaterialTheme.typography.bodySmall)
        }
        r.Show { res ->
            if (res.items.isEmpty()) EmptyBox("Sin resultados", "Tampoco apareció en las demás fuentes. Prueba con otro título.")
            else PosterGrid(res.items, nav, footer = { if (res.failed.isNotEmpty()) Text("No respondieron: " + res.failed.take(5).joinToString(", "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) },
                badge = { m -> m.sourceName.ifEmpty { null } })
        }
    }
}
