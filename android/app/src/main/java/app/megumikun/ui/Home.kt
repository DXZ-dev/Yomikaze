package app.megumikun.ui

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.navigation.NavHostController
import app.megumikun.App
import app.megumikun.go
import app.megumikun.data.*
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlin.math.sqrt

/** Candidatos de todas las fuentes (populares + recientes), guardados unos minutos para no recargar al volver al inicio. */
private object Pool { var items: List<Manga> = emptyList(); var at = 0L }

private fun key(g: String) = g.trim().lowercase()
private fun title(g: String) = g.trim().replaceFirstChar { it.uppercase() }

/** Perfil de gustos: géneros elegidos a mano (peso alto) + los de tu biblioteca, ponderados por lo que ya leíste. */
private fun taste(chosen: Set<String>, lib: List<Manga>): Map<String, Double> {
    val w = HashMap<String, Double>()
    chosen.forEach { w[key(it)] = (w[key(it)] ?: 0.0) + 6.0 }
    lib.forEach { m -> m.genres.forEach { g -> w[key(g)] = (w[key(g)] ?: 0.0) + 1.0 + minOf(m.readCount, 30) / 6.0 } }
    return w
}

private fun score(m: Manga, t: Map<String, Double>): Double {
    if (m.genres.isEmpty()) return 0.0
    return m.genres.sumOf { t[key(it)] ?: 0.0 } / sqrt(m.genres.size.toDouble())
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HomeScreen(nav: NavHostController) {
    val app = App.inst; val net = app.net
    val sp = remember { app.getSharedPreferences("taste", android.content.Context.MODE_PRIVATE) }
    var chosen by remember { mutableStateOf(sp.getStringSet("genres", emptySet())!!) }
    val lib = rememberCachedLoader("home-lib", kotlinx.serialization.builtins.ListSerializer(Manga.serializer())) { net.get<ListResp>("/library").items }
    val srv = rememberCachedLoader("home-srv", kotlinx.serialization.builtins.ListSerializer(DownloadedManga.serializer())) { net.get<DownloadsResp>("/downloads").items }
    val cnt = rememberLoader("home-cnt") { net.get<CountResp>("/notifications/count").counts.new }
    // racha de días y nivel: extras que nunca estorban si el servidor no responde
    val visit = rememberLoader("home-visit") { net.visit() to (runCatching { net.me()?.user?.username }.getOrNull() ?: "") }
    val xp = rememberLoader("home-xp") { net.xp() }
    val hctx = androidx.compose.ui.platform.LocalContext.current
    val visitNow = (visit.state as? Ui.Ok)?.v?.first
    val visitName = (visit.state as? Ui.Ok)?.v?.second ?: ""
    LaunchedEffect(visitNow?.new, visitNow?.streak) {
        if (visitNow != null && visitNow.new) android.widget.Toast.makeText(hctx, streakMessage(visitNow, visitName), android.widget.Toast.LENGTH_LONG).show()
    }
    val pool = rememberCachedLoader("home-pool", kotlinx.serialization.builtins.ListSerializer(Manga.serializer())) {
        if (Pool.items.isNotEmpty() && System.currentTimeMillis() - Pool.at < 15 * 60_000) Pool.items
        else coroutineScope {
            val a = async { runCatching { net.get<ListResp>("/explore/popular?page=1").items }.getOrDefault(emptyList()) }
            val b = async { runCatching { net.get<ListResp>("/explore/popular?page=2").items }.getOrDefault(emptyList()) }
            val c = async { runCatching { net.get<ListResp>("/explore/latest?page=1").items }.getOrDefault(emptyList()) }
            (a.await() + c.await() + b.await()).distinctBy { it.id }.also { if (it.isNotEmpty()) { Pool.items = it; Pool.at = System.currentTimeMillis() } }
        }
    }
    val offline by app.offline.items.collectAsState()
    val libItems = (lib.state as? Ui.Ok)?.v ?: emptyList()
    val libIds = libItems.map { it.id }.toSet()
    val candidates = ((pool.state as? Ui.Ok)?.v ?: emptyList()).filter { it.id !in libIds }
    val t = remember(chosen, libItems) { taste(chosen, libItems) }
    val topGenres = t.entries.sortedByDescending { it.value }.map { it.key }.take(4)
    val forYou = remember(candidates, t) { candidates.sortedByDescending { score(it, t) }.filter { score(it, t) > 0 }.take(7) }
    val poolGenres = remember(candidates) { candidates.flatMap { it.genres }.groupingBy { key(it) }.eachCount().entries.sortedByDescending { it.value }.map { it.key }.take(24) }
    var explore by remember { mutableStateOf("") }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
        item {
            Row(Modifier.statusBarsPadding().padding(start = 20.dp, end = 8.dp, top = 12.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text("Yomikaze", style = MaterialTheme.typography.headlineMedium)
                    Text(if (topGenres.isEmpty()) "¿Qué leemos hoy?" else "Hecho a tu gusto: " + topGenres.take(3).joinToString(" · ") { title(it) }, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                visitNow?.let { StreakChip(it) }
                (xp.state as? Ui.Ok)?.v?.let { Spacer(Modifier.width(6.dp)); XpChip(it) }
                val n = (cnt.state as? Ui.Ok)?.v ?: 0
                IconButton(onClick = { nav.navigate("updates") }) { BadgedBox(badge = { if (n > 0) Badge { Text("$n") } }) { Icon(Icons.Default.Notifications, "Novedades") } }
            }
        }
        // ---- destacados "Para ti" (carrusel grande) ----
        if (forYou.isNotEmpty()) item { Hero(forYou, t, nav) }
        else if (pool.state is Ui.Loading) item { Box(Modifier.fillMaxWidth().height(230.dp).padding(16.dp).clip(RoundedCornerShape(24.dp)).background(MaterialTheme.colorScheme.surfaceContainerHigh), Alignment.Center) { CircularProgressIndicator() } }

        // ---- elegir gustos (si aún no hay perfil) ----
        if (chosen.isEmpty() && libItems.size < 3 && poolGenres.isNotEmpty()) item {
            var sel by remember { mutableStateOf(setOf<String>()) }
            Card(Modifier.fillMaxWidth().padding(16.dp, 12.dp), shape = RoundedCornerShape(24.dp), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = .55f))) {
                Column(Modifier.padding(18.dp).animateContentSize()) {
                    Text("Cuéntanos qué te gusta", style = MaterialTheme.typography.titleLarge)
                    Text("Elige tus géneros y te recomendaremos mangas a tu medida.", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(top = 4.dp, bottom = 12.dp))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        poolGenres.take(16).forEach { g -> FilterChip(g in sel, { sel = if (g in sel) sel - g else sel + g }, label = { Text(title(g)) }) }
                    }
                    if (sel.isNotEmpty()) Button(onClick = { chosen = sel; sp.edit().putStringSet("genres", sel).apply() }, Modifier.padding(top = 10.dp)) { Text("Guardar mis gustos") }
                }
            }
        }

        // ---- continuar leyendo ----
        libItems.filter { it.resume != null && it.lastReadAt > 0 }.sortedByDescending { it.lastReadAt }.take(12).takeIf { it.isNotEmpty() }?.let { items ->
            item { SectionTitle("Continuar leyendo") }
            item { Row2(items) { m -> Poster(m, Modifier.width(128.dp), badge = m.resume?.let { "Cap. ${fmtNum(it.number)}" }) { m.resume?.chapterId?.takeIf { it > 0 }?.let { nav.navigate("reader/$it") } ?: nav.navigate("manga/${m.id}") } } }
        }

        // ---- fuente principal: lo descargado en el servidor ----
        // Lo descargado en el servidor, separado: normal (por géneros) y +18 aparte (solo si lo tienes activado)
        val srvItems = (srv.state as? Ui.Ok)?.v ?: emptyList()
        val srvNormal = srvItems.filter { !it.manga.adult }
        val srvAdult = srvItems.filter { it.manga.adult }
        item { SectionTitle("En tu servidor", "Ver todo") { nav.go("explore") } }
        item {
            srv.Show(loading = { Box(Modifier.fillMaxWidth().height(120.dp), Alignment.Center) { CircularProgressIndicator() } }) { _ ->
                if (srvNormal.isEmpty()) Text("Aún no hay mangas descargados en el servidor.", Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                else Row2(srvNormal.map { it.manga }) { m -> Poster(m, Modifier.width(128.dp), badge = "${srvNormal.first { it.manga.id == m.id }.chapters.size} cap.") { nav.navigate("manga/${m.id}") } }
            }
        }
        // secciones por género dentro del servidor (los 3 géneros con más mangas)
        srvNormal.flatMap { d -> d.manga.genres.map { key(it) } }.groupingBy { it }.eachCount().entries.filter { it.value >= 2 }.sortedByDescending { it.value }.take(3).forEach { (g, _) ->
            val row = srvNormal.filter { d -> d.manga.genres.any { key(it) == g } }
            item(key = "srv-g-$g") { SectionTitle("${title(g)} · en tu servidor") }
            item(key = "srv-r-$g") { Row2(row.map { it.manga }) { m -> Poster(m, Modifier.width(128.dp), badge = "${row.first { it.manga.id == m.id }.chapters.size} cap.") { nav.navigate("manga/${m.id}") } } }
        }
        if (srvAdult.isNotEmpty()) {
            item(key = "srv-adult") { SectionTitle("+18 · en tu servidor") }
            item(key = "srv-adult-r") { Row2(srvAdult.map { it.manga }) { m -> Poster(m, Modifier.width(128.dp), badge = "+18") { nav.navigate("manga/${m.id}") } } }
        }

        // ---- filas por género según tu perfil ----
        topGenres.forEach { g ->
            val row = candidates.filter { m -> m.genres.any { key(it) == g } }.sortedByDescending { score(it, t) }.take(14)
            if (row.size >= 3) {
                item(key = "g$g") { SectionTitle("Porque te gusta ${title(g)}") }
                item { Row2(row) { m -> Poster(m, Modifier.width(128.dp), badge = m.sourceName.ifEmpty { null }) { nav.navigate("manga/${m.id}") } } }
            }
        }

        // ---- descubrir por género (chips + fila) ----
        if (poolGenres.isNotEmpty()) {
            item { SectionTitle("Descubre por género") }
            item {
                LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(poolGenres, key = { it }) { g -> FilterChip(explore == g, { explore = if (explore == g) "" else g }, label = { Text(title(g)) }) }
                }
            }
            if (explore.isNotEmpty()) {
                val row = candidates.filter { m -> m.genres.any { key(it) == explore } }
                item(key = "ex$explore") { Spacer(Modifier.height(10.dp)); Row2(row) { m -> Poster(m, Modifier.width(128.dp), badge = m.sourceName.ifEmpty { null }) { nav.navigate("manga/${m.id}") } } }
            }
        }

        // ---- en el teléfono / sin leer ----
        if (offline.isNotEmpty()) {
            item { SectionTitle("En tu teléfono", "Ver todo") { nav.go("downloads") } }
            item { Row2(offline.distinctBy { it.manga.id }) { o -> Poster(Manga(o.manga.id, cover = o.manga.cover, title = o.manga.title), Modifier.width(128.dp), badge = "${offline.count { it.manga.id == o.manga.id }} cap.") { nav.navigate("manga/${o.manga.id}") } } }
        }
        libItems.filter { it.unread > 0 }.take(12).takeIf { it.isNotEmpty() }?.let { items ->
            item { SectionTitle("Con capítulos sin leer") }
            item { Row2(items) { m -> Poster(m, Modifier.width(128.dp), badge = "${m.unread} nuevos") { nav.navigate("manga/${m.id}") } } }
        }
        // ---- editar gustos ----
        if (poolGenres.isNotEmpty()) item {
            var edit by remember { mutableStateOf(false) }
            Column(Modifier.padding(16.dp, 20.dp)) {
                TextButton(onClick = { edit = !edit }) { Icon(Icons.Default.Tune, null); Spacer(Modifier.width(8.dp)); Text(if (edit) "Cerrar" else "Ajustar mis gustos") }
                if (edit) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    poolGenres.forEach { g -> val on = chosen.any { key(it) == g }
                        FilterChip(on, { chosen = if (on) chosen.filter { key(it) != g }.toSet() else chosen + g; sp.edit().putStringSet("genres", chosen).apply() }, label = { Text(title(g)) }) }
                }
            }
        }
        if (lib.state is Ui.Err && srv.state is Ui.Err && pool.state is Ui.Err) item { ErrorBox((lib.state as Ui.Err).msg, (lib.state as Ui.Err).offline) { lib.reload(); srv.reload(); pool.reload() } }
    }
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
private fun Hero(items: List<Manga>, t: Map<String, Double>, nav: NavHostController) {
    val ps = rememberPagerState { items.size }
    LaunchedEffect(items.size) { while (true) { delay(5500); if (items.size > 1) ps.animateScrollToPage((ps.currentPage + 1) % items.size) } }
    Column {
        HorizontalPager(ps, contentPadding = PaddingValues(horizontal = 20.dp), pageSpacing = 12.dp) { i ->
            val m = items[i]
            val match = m.genres.filter { (t[key(it)] ?: 0.0) > 0 }.take(3)
            Box(Modifier.fillMaxWidth().height(230.dp).clip(RoundedCornerShape(26.dp)).clickable { nav.navigate("manga/${m.id}") }) {
                Cover(m, Modifier.fillMaxSize())
                Box(Modifier.matchParentSize().background(Brush.horizontalGradient(listOf(Color(0xEE0B0B12), Color(0x990B0B12), Color.Transparent))))
                Box(Modifier.matchParentSize().background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xAA000000)), startY = 300f)))
                Column(Modifier.align(Alignment.CenterStart).padding(20.dp).fillMaxWidth(.62f)) {
                    if (match.isNotEmpty()) Surface(shape = RoundedCornerShape(50), color = Pink.copy(alpha = .9f)) { Text("Para ti · " + match.joinToString(", ") { title(it) }, Modifier.padding(horizontal = 10.dp, vertical = 3.dp), style = MaterialTheme.typography.labelSmall, color = Color(0xFF3A0A22), maxLines = 1, overflow = TextOverflow.Ellipsis) }
                    Text(m.title, Modifier.padding(top = 8.dp), style = MaterialTheme.typography.titleLarge, color = Color.White, maxLines = 3, overflow = TextOverflow.Ellipsis)
                    if (m.description.isNotBlank()) Text(m.description, Modifier.padding(top = 4.dp), style = MaterialTheme.typography.bodySmall, color = Color(0xFFD7D5E6), maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Button(onClick = { nav.navigate("manga/${m.id}") }, Modifier.padding(top = 10.dp), shape = RoundedCornerShape(50), contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp)) { Icon(Icons.Default.PlayArrow, null, Modifier.size(18.dp)); Spacer(Modifier.width(4.dp)); Text("Ver") }
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 10.dp), horizontalArrangement = Arrangement.Center) {
            repeat(items.size) { i -> Box(Modifier.padding(3.dp).size(if (ps.currentPage == i) 18.dp else 6.dp, 6.dp).clip(RoundedCornerShape(50)).background(if (ps.currentPage == i) Violet else MaterialTheme.colorScheme.outline)) }
        }
    }
}

@Composable
private fun <T> Row2(items: List<T>, card: @Composable (T) -> Unit) =
    LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) { items(items) { card(it) } }
