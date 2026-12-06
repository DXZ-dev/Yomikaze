package app.megumikun.ui

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.ui.draw.alpha
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.navigation.NavHostController
import app.megumikun.App
import app.megumikun.data.*
import app.megumikun.work.Workers
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.add

// ---------------- detalle ----------------
@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun MangaScreen(nav: NavHostController, id: Long) {
    val app = App.inst; val net = app.net
    val scope = rememberCoroutineScope()
    val snack = remember { SnackbarHostState() }
    val phone by app.offline.items.collectAsState()
    val prog by app.offline.progress.collectAsState()
    val offlineChapters = phone.filter { it.manga.id == id }
    val info = rememberLoader("manga$id") { net.get<MangaResp>("/manga/$id").manga }
    val chs = rememberLoader("chapters$id") { net.get<ChaptersResp>("/manga/$id/chapters").chapters }
    val copies = rememberLoader("copies$id") { net.get<CopiesResp>("/manga/$id/server-copies").copies }
    var sel by remember { mutableStateOf(setOf<Long>()) }
    var askDelete by remember { mutableStateOf(false) }
    var asc by remember { mutableStateOf(false) }
    var expanded by remember { mutableStateOf(false) }
    var inLib by remember { mutableStateOf<Boolean?>(null) }
    val isAdmin = remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { runCatching { isAdmin.value = net.get<MeResp>("/me").user?.role == "admin" } }
    Scaffold(containerColor = MaterialTheme.colorScheme.background, snackbarHost = { SnackbarHost(snack) }) { pad ->
        // sin conexión: se muestran los capítulos guardados en el teléfono
        val fallback = (info.state as? Ui.Err)?.takeIf { offlineChapters.isNotEmpty() }
        if (info.state is Ui.Loading && offlineChapters.isEmpty()) { Centered { CircularProgressIndicator() }; return@Scaffold }
        if (info.state is Ui.Err && offlineChapters.isEmpty()) { ErrorBox((info.state as Ui.Err).msg, (info.state as Ui.Err).offline) { info.reload(); chs.reload() }; return@Scaffold }
        val m: Manga = (info.state as? Ui.Ok)?.v ?: Manga(id, cover = offlineChapters.first().manga.cover, title = offlineChapters.first().manga.title)
        val chapters: List<Chapter> = ((chs.state as? Ui.Ok)?.v ?: offlineChapters.map { it.chapter }).let { if (asc) it.sortedBy { c -> c.number } else it.sortedByDescending { c -> c.number } }
        val inLibrary = inLib ?: m.inLibrary
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 96.dp + pad.calculateBottomPadding())) {
            item {
                Box(Modifier.fillMaxWidth()) {
                    CoverImg(m.id, m.cover, Modifier.fillMaxWidth().height(340.dp).blur(28.dp))
                    Box(Modifier.matchParentSize().background(Brush.verticalGradient(listOf(Color(0x66000000), MaterialTheme.colorScheme.background))))
                    IconButton(onClick = { nav.popBackStack() }, Modifier.statusBarsPadding().padding(4.dp)) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Atrás") }
                    Row(Modifier.align(Alignment.BottomStart).padding(16.dp), verticalAlignment = Alignment.Bottom) {
                        CoverImg(m.id, m.cover, Modifier.width(130.dp).aspectRatio(0.7f).clip(RoundedCornerShape(16.dp)))
                        Column(Modifier.padding(start = 14.dp)) {
                            Text(m.title, style = MaterialTheme.typography.headlineSmallX, maxLines = 4, overflow = TextOverflow.Ellipsis)
                            if (m.author.isNotEmpty()) Text(m.author, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
                            Row(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                if (m.status.isNotEmpty()) Tag(m.status)
                                if (m.sourceName.isNotEmpty()) Tag(m.sourceName)
                            }
                        }
                    }
                }
            }
            if (fallback != null) item { Surface(Modifier.fillMaxWidth().padding(horizontal = 16.dp), shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.errorContainer) { Text("Sin conexión: mostrando lo guardado en el teléfono.", Modifier.padding(12.dp)) } }
            // PRIORIDAD: si el servidor ya tiene copia descargada, sugerir leer de ahí
            (copies.state as? Ui.Ok)?.v?.filter { it.mangaId != id && it.chapters > 0 }?.firstOrNull()?.let { c ->
                item {
                    Card(Modifier.fillMaxWidth().padding(16.dp, 8.dp).clickable { nav.navigate("manga/${c.mangaId}") }, colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer)) {
                        Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                            Icon(ServerIcon, null); Spacer(Modifier.width(12.dp))
                            Column(Modifier.weight(1f)) { Text("Disponible en tu servidor", style = MaterialTheme.typography.titleMedium); Text("${c.chapters} capítulos descargados. Léelo desde ahí: más rápido y sin gastar datos.", style = MaterialTheme.typography.bodySmall) }
                            Icon(Icons.Default.ChevronRight, null)
                        }
                    }
                }
            }
            item {
                Row(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    val next = chapters.sortedBy { it.number }.let { l -> l.firstOrNull { !it.read } ?: l.firstOrNull() }
                    Button(onClick = { next?.let { nav.navigate("reader/${it.id}") } }, Modifier.weight(1f).height(50.dp), shape = RoundedCornerShape(16.dp), enabled = next != null) {
                        Icon(Icons.Default.PlayArrow, null); Spacer(Modifier.width(6.dp))
                        Text(if (m.readCount > 0 || m.resume?.started == true) "Continuar" else "Empezar a leer")
                    }
                    if (fallback == null) FilledTonalIconButton(onClick = {
                        val nxt = chapters.sortedBy { it.number }.filter { !it.read && !app.offline.has(it.id) }.take(5).map { it.id }
                        if (nxt.isEmpty()) scope.launch { snack.showSnackbar("No hay capítulos pendientes por descargar") }
                        else { Workers.download(app, nxt, wifi(app)); scope.launch { snack.showSnackbar("Descargando los próximos ${nxt.size} capítulos al teléfono…") } }
                    }, Modifier.size(50.dp)) { Icon(Icons.Default.DownloadForOffline, "Descargar los próximos 5") }
                    if (fallback == null) { val shareCtx = androidx.compose.ui.platform.LocalContext.current
                        FilledTonalIconButton(onClick = {
                            val url = net.base.trimEnd('/') + "/m/$id"
                            val i = android.content.Intent(android.content.Intent.ACTION_SEND).apply { type = "text/plain"; putExtra(android.content.Intent.EXTRA_TEXT, "Mira «${m.title}» en Yomikaze 📖\n$url") }
                            shareCtx.startActivity(android.content.Intent.createChooser(i, "Compartir con un amigo"))
                        }, Modifier.size(50.dp)) { Icon(Icons.Default.Share, "Compartir") } }
                    if (fallback == null) FilledTonalIconButton(onClick = {
                        scope.launch {
                            try { if (inLibrary) net.send("DELETE", "/library/$id") else net.send("PUT", "/library/$id"); inLib = !inLibrary } catch (e: ApiError) { snack.showSnackbar(e.message ?: "Error") }
                        }
                    }, Modifier.size(50.dp)) { Icon(if (inLibrary) Icons.Default.Favorite else Icons.Default.FavoriteBorder, "Biblioteca", tint = if (inLibrary) Pink else LocalContentColorX()) }
                }
            }
            if (fallback == null) item {
                var on by remember(id) { mutableStateOf(app.smart.enabled(id)) }
                Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp).clip(RoundedCornerShape(14.dp)).background(MaterialTheme.colorScheme.surfaceContainer).clickable {
                    on = !on; app.smart.set(id, on); if (on) { Workers.smartNow(app); scope.launch { snack.showSnackbar("Descarga inteligente activada: tendrás los próximos ${app.smart.ahead} capítulos en el teléfono") } }
                }.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.AutoMode, null, tint = Violet); Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) { Text("Descarga inteligente", style = MaterialTheme.typography.titleSmall); Text("Mantiene los próximos ${app.smart.ahead} capítulos sin leer en el teléfono", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    Switch(on, { on = it; app.smart.set(id, it); if (it) Workers.smartNow(app) })
                }
            }
            if (m.genres.isNotEmpty()) item { LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) { items(m.genres) { Tag(it) } } }
            if (m.description.isNotBlank()) item {
                Text(m.description, Modifier.padding(16.dp).clickable { expanded = !expanded }.animateContentSize(), maxLines = if (expanded) 100 else 4, overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
            }
            item {
                Row(Modifier.padding(start = 16.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("${chapters.size} capítulos", style = MaterialTheme.typography.titleLarge, modifier = Modifier.weight(1f))
                    IconButton(onClick = { sel = if (sel.size >= chapters.size && chapters.isNotEmpty()) emptySet() else chapters.map { it.id }.toSet() }) { Icon(Icons.Default.SelectAll, "Seleccionar todo") }
                    IconButton(onClick = { asc = !asc }) { Icon(Icons.Default.SwapVert, "Orden") }
                    if (fallback == null) IconButton(onClick = { chs.reload() }) { Icon(Icons.Default.Refresh, "Actualizar") }
                }
            }
            if (chs.state is Ui.Loading && offlineChapters.isEmpty()) item { Box(Modifier.fillMaxWidth().padding(24.dp), Alignment.Center) { CircularProgressIndicator() } }
            if (chs.state is Ui.Err && offlineChapters.isEmpty()) item { ErrorBox((chs.state as Ui.Err).msg, (chs.state as Ui.Err).offline) { chs.reload() } }
            items(chapters, key = { it.id }) { c ->
                val onPhone = app.offline.has(c.id); val p = prog[c.id]
                val selected = c.id in sel
                ListItem(
                    modifier = Modifier.combinedClickable(onClick = { if (sel.isNotEmpty()) sel = if (selected) sel - c.id else sel + c.id else nav.navigate("reader/${c.id}") },
                        onLongClick = { sel = sel + c.id }),
                    colors = ListItemDefaults.colors(containerColor = if (selected) MaterialTheme.colorScheme.primaryContainer else Color.Transparent),
                    headlineContent = { Text("Capítulo ${fmtNum(c.number)}" + if (c.title.isNotBlank() && c.title != "Capítulo ${fmtNum(c.number)}") " · ${c.title}" else "", maxLines = 1, overflow = TextOverflow.Ellipsis,
                        color = if (c.read) MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .6f) else MaterialTheme.colorScheme.onSurface) },
                    supportingContent = { Text(listOfNotNull(c.scanlator.takeIf { it.isNotBlank() }, c.lang.takeIf { it.isNotBlank() }?.uppercase(), if (c.page > 0 && !c.read) "pág. ${c.page + 1}" else null).joinToString(" · "), style = MaterialTheme.typography.bodySmall) },
                    trailingContent = {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                            if (c.download == "done") Icon(ServerIcon, "En el servidor", Modifier.size(18.dp), tint = MaterialTheme.colorScheme.tertiary)
                            when {
                                p != null -> CircularProgressIndicator(progress = { p }, Modifier.size(22.dp), strokeWidth = 2.5.dp)
                                onPhone -> Icon(Icons.Default.PhoneAndroid, "En el teléfono", Modifier.size(18.dp), tint = Violet)
                                fallback == null -> IconButton(onClick = { Workers.download(app, listOf(c.id), wifi(app)); scope.launch { snack.showSnackbar("Descargando capítulo ${fmtNum(c.number)} al teléfono…") } }) { Icon(Icons.Default.Download, "Descargar al teléfono") }
                            }
                            if (c.read) Icon(Icons.Default.Done, "Leído", Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    })
            }
        }
        if (askDelete && sel.isNotEmpty()) {
            val onPhoneIds = sel.filter { app.offline.has(it) }; val srvIds = sel.filter { id -> chapters.firstOrNull { it.id == id }?.download == "done" }
            AlertDialog(onDismissRequest = { askDelete = false }, title = { Text("Borrar ${sel.size} capítulo(s)") },
                text = { Text("Del teléfono: ${onPhoneIds.size}" + if (isAdmin.value) " · Del servidor: ${srvIds.size}" else "") },
                confirmButton = { Row {
                    TextButton(onClick = { askDelete = false; onPhoneIds.forEach { app.offline.remove(it) }; sel = emptySet(); scope.launch { snack.showSnackbar("Borrado del teléfono") } }, enabled = onPhoneIds.isNotEmpty()) { Text("Del teléfono") }
                    if (isAdmin.value) TextButton(onClick = { askDelete = false; val ids = srvIds; sel = emptySet(); scope.launch { ids.forEach { runCatching { net.send("DELETE", "/downloads/$it") } }; snack.showSnackbar("Borrado del servidor"); chs.reload() } }, enabled = srvIds.isNotEmpty()) { Text("Del servidor") }
                } }, dismissButton = { TextButton(onClick = { askDelete = false }) { Text("Cancelar") } })
        }
        if (sel.isNotEmpty()) Box(Modifier.fillMaxSize().padding(bottom = pad.calculateBottomPadding()), Alignment.BottomCenter) {
            Surface(Modifier.padding(16.dp), shape = RoundedCornerShape(24.dp), color = MaterialTheme.colorScheme.surfaceContainerHighest, shadowElevation = 8.dp) {
                Row(Modifier.padding(horizontal = 8.dp).horizontalScroll(rememberScrollState()), verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = { sel = emptySet() }) { Icon(Icons.Default.Close, "Cancelar") }
                    Text("${sel.size}", Modifier.padding(end = 4.dp))
                    TextButton(onClick = { sel = if (sel.size >= chapters.size) emptySet() else chapters.map { it.id }.toSet() }) { Icon(Icons.Default.SelectAll, null); Spacer(Modifier.width(4.dp)); Text(if (sel.size >= chapters.size) "Ninguno" else "Todo") }
                    TextButton(onClick = { Workers.download(app, sel.toList(), wifi(app)); sel = emptySet(); scope.launch { snack.showSnackbar("Descarga al teléfono iniciada") } }) { Icon(Icons.Default.PhoneAndroid, null); Spacer(Modifier.width(4.dp)); Text("Teléfono") }
                    if (isAdmin.value) TextButton(onClick = { val ids = sel.toList(); sel = emptySet(); scope.launch { try { net.send("POST", "/downloads", buildJsonObject { put("chapterIds", buildJsonArray { ids.forEach { add(it) } }) }); snack.showSnackbar("En cola para descargar al servidor") } catch (e: ApiError) { snack.showSnackbar(e.message ?: "Error") } } }) { Icon(ServerIcon, null); Spacer(Modifier.width(4.dp)); Text("Servidor") }
                    TextButton(onClick = { val ids = sel.toList(); sel = emptySet(); scope.launch { runCatching { net.send("POST", "/chapters/read", buildJsonObject { put("ids", buildJsonArray { ids.forEach { add(it) } }); put("read", true) }) }; chs.reload() } }) { Icon(Icons.Default.Done, null); Spacer(Modifier.width(4.dp)); Text("Leído") }
                    TextButton(onClick = { val ids = sel.toList(); sel = emptySet(); scope.launch { runCatching { net.send("POST", "/chapters/read", buildJsonObject { put("ids", buildJsonArray { ids.forEach { add(it) } }); put("read", false) }) }; chs.reload() } }) { Text("No leído") }
                    TextButton(onClick = { askDelete = true }) { Icon(Icons.Default.Delete, null); Spacer(Modifier.width(4.dp)); Text("Borrar") }
                }
            }
        }
    }
}
private val androidx.compose.material3.Typography.headlineSmallX get() = headlineSmall.copy(fontWeight = androidx.compose.ui.text.font.FontWeight.ExtraBold)
@Composable private fun LocalContentColorX() = androidx.compose.material3.LocalContentColor.current
fun wifi(app: App) = app.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE).getBoolean("wifiOnly", false)

// ---------------- novedades ----------------
@Composable
fun UpdatesScreen(nav: NavHostController) {
    val net = App.inst.net; val scope = rememberCoroutineScope()
    val r = rememberLoader("updates") { net.get<NotifResp>("/notifications?limit=60") }
    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = { nav.popBackStack() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Atrás") }
            Text("Novedades", Modifier.weight(1f), style = MaterialTheme.typography.headlineSmall)
            TextButton(onClick = { scope.launch { runCatching { net.send("POST", "/library/refresh") }; r.reload() } }) { Text("Buscar ahora") }
        }
        r.Show { d ->
            if (d.items.isEmpty()) EmptyBox("Todo al día", "Cuando salgan capítulos nuevos de tu biblioteca te avisaremos aquí y con una notificación.")
            else LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                items(d.items, key = { it.id }) { n ->
                    Card(Modifier.fillMaxWidth().clickable {
                        scope.launch { runCatching { net.send("PUT", "/notifications/${n.id}", buildJsonObject { put("state", "read") }) } }
                        nav.navigate("manga/${n.mangaId}")
                    }, colors = CardDefaults.cardColors(containerColor = if (n.state == "new") MaterialTheme.colorScheme.primaryContainer.copy(alpha = .5f) else MaterialTheme.colorScheme.surfaceContainer)) {
                        Row(Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                            CoverImg(n.mangaId, n.cover, Modifier.size(52.dp, 74.dp).clip(RoundedCornerShape(10.dp)))
                            Column(Modifier.padding(start = 12.dp).weight(1f)) {
                                Text(n.title, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Text(if (n.count > 1) "${n.count} capítulos nuevos (${fmtNum(n.firstNumber)}–${fmtNum(n.lastNumber)})" else "Capítulo ${fmtNum(n.lastNumber)}", style = MaterialTheme.typography.bodyMedium)
                                Text(n.sourceName, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
                            }
                            if (n.downloaded) Icon(ServerIcon, "Ya en el servidor", tint = MaterialTheme.colorScheme.tertiary)
                        }
                    }
                }
            }
        }
    }
}

// ---------------- más / ajustes / fuentes ----------------
@Composable
fun MoreScreen(nav: NavHostController, onLogout: () -> Unit) {
    val net = App.inst.net
    val me = rememberLoader("me") { net.get<MeResp>("/me") }
    val st = rememberLoader("stats") { net.get<Stats>("/stats") }
    Column(Modifier.fillMaxSize().statusBarsPadding().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("Más", style = MaterialTheme.typography.headlineMedium)
        Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
            Column(Modifier.padding(16.dp)) {
                Text((me.state as? Ui.Ok)?.v?.user?.username ?: "…", style = MaterialTheme.typography.titleLarge)
                Text(net.base, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
                (st.state as? Ui.Ok)?.v?.let { s -> Row(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) { Tag("${s.chaptersRead} leídos"); Tag("${s.library} en biblioteca"); if (s.streak > 0) Tag("🔥 ${s.streak} días"); Tag("Nv. ${s.level}") } }
            }
        }
        val sync = rememberLoader("sync") { net.get<SyncResp>("/app/sync") }
        Surface(Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp), color = MaterialTheme.colorScheme.surfaceContainer) {
            Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                Icon(if (sync.state is Ui.Ok) Icons.Default.CloudDone else Icons.Default.CloudOff, null, tint = if (sync.state is Ui.Ok) MaterialTheme.colorScheme.tertiary else MaterialTheme.colorScheme.error)
                Column(Modifier.padding(start = 12.dp).weight(1f)) {
                    val ok = (sync.state as? Ui.Ok)?.v
                    Text(if (ok != null) "Conectado al servidor ${ok.serverVersion}" else if (sync.state is Ui.Loading) "Sincronizando…" else "Sin conexión", style = MaterialTheme.typography.titleSmall)
                    Text(if (ok != null) "App ${Updater.installedName(androidx.compose.ui.platform.LocalContext.current)}" + (if (ok.apk.available && ok.apk.versionCode > Updater.installedCode(androidx.compose.ui.platform.LocalContext.current)) " · hay una versión nueva (${ok.apk.versionName})" else " · al día") else (sync.state as? Ui.Err)?.msg ?: "", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                TextButton(onClick = { sync.reload() }) { Text("Sincronizar") }
            }
        }
        MenuRow(Icons.Default.EmojiEvents, "Mis logros y racha") { nav.navigate("achievements") }
        MenuRow(Icons.Default.Notifications, "Novedades") { nav.navigate("updates") }
        MenuRow(Icons.Default.Tune, "Fuentes de manga") { nav.navigate("sources") }
        MenuRow(Icons.Default.Settings, "Ajustes de la app") { nav.navigate("settings") }
        MenuRow(Icons.AutoMirrored.Filled.Logout, "Cerrar sesión", onLogout)
    }
}
@Composable private fun MenuRow(icon: androidx.compose.ui.graphics.vector.ImageVector, text: String, onClick: () -> Unit) =
    Surface(Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).clickable(onClick = onClick), color = MaterialTheme.colorScheme.surfaceContainer, shape = RoundedCornerShape(16.dp)) {
        Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) { Icon(icon, null, tint = Violet); Spacer(Modifier.width(14.dp)); Text(text, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium); Icon(Icons.Default.ChevronRight, null) }
    }

@Composable
fun SourcesScreen(nav: NavHostController) {
    val net = App.inst.net; val scope = rememberCoroutineScope()
    val r = rememberLoader("src-all") { net.get<SourcesResp>("/sources?catalog=all").sources }
    val favs by Prefs2.favs
    LaunchedEffect(Unit) { runCatching { (net.prefs()["favSources"] as? kotlinx.serialization.json.JsonArray)?.mapNotNull { (it as? kotlinx.serialization.json.JsonPrimitive)?.content }?.let { Prefs2.favs.value = it } } }
    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(verticalAlignment = Alignment.CenterVertically) { IconButton(onClick = { nav.popBackStack() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Atrás") }; Text("Fuentes", style = MaterialTheme.typography.headlineSmall) }
        Text("Marca tus favoritas (⭐): aparecen como atajos en Explorar y se sincronizan con tu cuenta en el servidor y en el panel web. Las fuentes nuevas las instala el administrador y salen aquí solas.", Modifier.padding(16.dp, 4.dp), color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
        r.Show { list ->
            LazyColumn(contentPadding = PaddingValues(bottom = 24.dp)) {
                items(list.sortedWith(compareByDescending<SourceInfo> { it.id in favs }.thenBy { it.name }), key = { it.id }) { s ->
                    ListItem(headlineContent = { Text(s.name) },
                        supportingContent = { Text(listOfNotNull(s.lang.uppercase().takeIf { it.isNotBlank() }, when (s.health) { "ok" -> "operativa"; "slow" -> "lenta"; "down" -> "caída"; else -> null }, if (s.adult) "+18" else null).joinToString(" · ")) },
                        leadingContent = { AsyncSourceIcon(s.id) },
                        trailingContent = { IconButton(onClick = {
                            val n = if (s.id in favs) favs - s.id else favs + s.id; Prefs2.favs.value = n
                            scope.launch { runCatching { net.savePrefs(mapOf("favSources" to kotlinx.serialization.json.JsonArray(n.map { kotlinx.serialization.json.JsonPrimitive(it) }))) } }
                        }) { Icon(if (s.id in favs) Icons.Default.Star else Icons.Default.StarBorder, "Favorita", tint = if (s.id in favs) Pink else MaterialTheme.colorScheme.onSurfaceVariant) } })
                }
            }
        }
    }
}
@Composable private fun AsyncSourceIcon(id: String) = coil3.compose.AsyncImage(App.inst.net.abs("/api/sources/$id/icon"), null, Modifier.size(40.dp).clip(RoundedCornerShape(10.dp)).background(MaterialTheme.colorScheme.surfaceContainerHigh))

@Composable
fun SettingsScreen(nav: NavHostController, onLogout: () -> Unit, onChangeServer: () -> Unit) {
    var askServer by remember { mutableStateOf(false) }
    val isAdmin = remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { runCatching { isAdmin.value = App.inst.net.get<MeResp>("/me").user?.role == "admin" } }
    val ctx = androidx.compose.ui.platform.LocalContext.current
    val sp = remember { ctx.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE) }
    var notify by remember { mutableStateOf(sp.getBoolean("notify", true)) }
    var wifiOnly by remember { mutableStateOf(sp.getBoolean("wifiOnly", false)) }
    var mode by remember { mutableStateOf(sp.getString("readerMode", "webtoon")!!) }
    var rtl by remember { mutableStateOf(sp.getBoolean("rtl", true)) }
    val phone by App.inst.offline.items.collectAsState()
    Column(Modifier.fillMaxSize().statusBarsPadding().verticalScroll(rememberScrollState())) {
        Row(verticalAlignment = Alignment.CenterVertically) { IconButton(onClick = { nav.popBackStack() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Atrás") }; Text("Ajustes", style = MaterialTheme.typography.headlineSmall) }
        SettingTitle("Servidor")
        Text(App.inst.net.base, Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
        OutlinedButton(onClick = { askServer = true }, Modifier.padding(16.dp, 8.dp)) { Icon(Icons.Default.Dns, null); Spacer(Modifier.width(8.dp)); Text("Cambiar servidor") }
        if (askServer) AlertDialog(onDismissRequest = { askServer = false }, title = { Text("Cambiar de servidor") },
            text = { Text("Se cerrará tu sesión actual y podrás escribir otra dirección. Lo descargado en el teléfono se conserva.") },
            confirmButton = { TextButton(onClick = { askServer = false; onChangeServer() }) { Text("Continuar") } }, dismissButton = { TextButton(onClick = { askServer = false }) { Text("Cancelar") } })
        SettingTitle("Apariencia")
        var theme by remember { mutableStateOf(ThemePref.mode) }
        Row(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("dark" to "Oscuro", "light" to "Claro", "system" to "Sistema").forEach { (k, l) -> FilterChip(theme == k, { theme = k; ThemePref.mode = k; sp.edit().putString("theme", k).apply() }, label = { Text(l) }) }
        }
        Text("Tamaño de las portadas", Modifier.padding(16.dp, 12.dp, 16.dp, 4.dp))
        var cover by remember { mutableIntStateOf(sp.getInt("coverDp", 112)) }
        Row(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf(92 to "Pequeñas", 112 to "Normales", 144 to "Grandes").forEach { (d, l) -> FilterChip(cover == d, { cover = d; sp.edit().putInt("coverDp", d).apply() }, label = { Text(l) }) }
        }
        if (isAdmin.value) AdminCard()
        SettingTitle("Lector")
        Text("Modo de lectura", Modifier.padding(16.dp, 4.dp))
        Row(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            FilterChip(mode == "webtoon", { mode = "webtoon"; sp.edit().putString("readerMode", "webtoon").apply() }, label = { Text("Vertical continuo") })
            FilterChip(mode == "paged", { mode = "paged"; sp.edit().putString("readerMode", "paged").apply() }, label = { Text("Página a página") })
        }
        SwitchRow("Pasar páginas de derecha a izquierda (manga)", rtl) { rtl = it; sp.edit().putBoolean("rtl", it).apply() }
        SettingTitle("Notificaciones")
        SwitchRow("Avisarme de capítulos nuevos de mi biblioteca", notify) { notify = it; sp.edit().putBoolean("notify", it).apply() }
        SettingTitle("Descargas")
        SwitchRow("Descargar al teléfono solo con Wi‑Fi", wifiOnly) { wifiOnly = it; sp.edit().putBoolean("wifiOnly", it).apply() }
        Text("${phone.size} capítulo(s) en el teléfono · ${fmtBytes(App.inst.offline.totalBytes())}", Modifier.padding(16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (phone.isNotEmpty()) OutlinedButton(onClick = { phone.toList().forEach { App.inst.offline.remove(it.chapter.id) } }, Modifier.padding(horizontal = 16.dp)) { Text("Borrar todo del teléfono") }
        SettingTitle("Descargas inteligentes")
        val smart = App.inst.smart
        var ahead by remember { mutableIntStateOf(smart.ahead) }; var delRead by remember { mutableStateOf(smart.deleteRead) }
        var allR by remember { mutableStateOf(smart.allReading) }; var cap by remember { mutableIntStateOf(smart.capMb) }
        Text("Cuántos capítulos adelantados mantener", Modifier.padding(16.dp, 4.dp))
        Row(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) { listOf(3, 5, 10, 20).forEach { n -> FilterChip(ahead == n, { ahead = n; smart.ahead = n }, label = { Text("$n") }) } }
        SwitchRow("Aplicar a toda mi lista «Leyendo»", allR) { allR = it; smart.allReading = it; if (it) Workers.smartNow(App.inst) }
        var autoNew by remember { mutableStateOf(smart.autoNew) }
        SwitchRow("Descargar al teléfono los capítulos nuevos de mi biblioteca", autoNew) { autoNew = it; smart.autoNew = it }
        SwitchRow("Borrar del teléfono los capítulos ya leídos", delRead) { delRead = it; smart.deleteRead = it }
        Text("Límite de espacio para descargas automáticas", Modifier.padding(16.dp, 8.dp, 16.dp, 4.dp))
        Row(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) { listOf(1024 to "1 GB", 2048 to "2 GB", 5120 to "5 GB", 0 to "Sin límite").forEach { (mb, l) -> FilterChip(cap == mb, { cap = mb; smart.capMb = mb }, label = { Text(l) }) } }
        Text("Se revisa cada hora con batería y espacio suficientes, y respeta «Solo con Wi‑Fi». ${smart.ids().size} serie(s) activadas a mano.", Modifier.padding(16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
        SettingTitle("Ayuda")
        var guide by remember { mutableStateOf(false) }
        OutlinedButton(onClick = { guide = true }, Modifier.padding(16.dp, 8.dp)) { Text("Ver la guía de uso") }
        if (guide) GuideDialog { guide = false }
        var support by remember { mutableStateOf(false) }
        OutlinedButton(onClick = { support = true }, Modifier.padding(16.dp, 0.dp, 16.dp, 8.dp)) { Text("Contactar con soporte") }
        if (support) SupportDialog(App.inst.net.let { (rememberLoader("me") { it.get<MeResp>("/me") }.state as? Ui.Ok)?.v?.user?.username ?: "" }) { support = false }
        SettingTitle("Cuenta")
        OutlinedButton(onClick = onLogout, Modifier.padding(16.dp)) { Text("Cerrar sesión") }
        Text("Yomikaze ${Updater.installedName(ctx)} · ${App.inst.net.base}", Modifier.padding(16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
    }
}
@Composable private fun SettingTitle(t: String) = Text(t, Modifier.padding(16.dp, 20.dp, 16.dp, 4.dp), color = Violet, style = MaterialTheme.typography.labelLarge)
@Composable private fun SwitchRow(t: String, v: Boolean, on: (Boolean) -> Unit) = Row(Modifier.fillMaxWidth().clickable { on(!v) }.padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) { Text(t, Modifier.weight(1f)); Switch(v, on) }

/** Estado del servidor para administradores: fuentes, disco, última copia e informes de errores de la app. */
@Composable
private fun AdminCard() {
    val info = rememberLoader("admin-info") { App.inst.net.get<AdminInfo>("/admin/info") }
    var crashes by remember { mutableStateOf<List<CrashItem>?>(null) }
    val scope = rememberCoroutineScope()
    SettingTitle("Estado del servidor")
    when (val s = info.state) {
        is Ui.Ok -> {
            val i = s.v
            val ok = i.sources.count { it.status == "ok" }; val down = i.sources.filter { it.status == "down" }
            Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text("Versión ${i.version} · fuentes: $ok de ${i.sources.size} activas" + if (down.isNotEmpty()) " · caídas: " + down.joinToString { it.name } else "")
                Text("Disco libre: ${fmtBytes(i.diskFree)} de ${fmtBytes(i.diskTotal)} · descargas: ${fmtBytes(i.downloadBytes)}", color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(if (i.lastBackupAt > 0) "Última copia de seguridad: " + java.text.SimpleDateFormat("d MMM HH:mm", java.util.Locale.getDefault()).format(java.util.Date(i.lastBackupAt * 1000)) else "Aún no hay copias automáticas", color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            TextButton(onClick = { scope.launch { crashes = runCatching { App.inst.net.get<CrashList>("/admin/crashes").items }.getOrDefault(emptyList()) } }, Modifier.padding(horizontal = 8.dp)) { Text("Errores de la app (${i.crashes})") }
            crashes?.let { list ->
                if (list.isEmpty()) Text("Sin informes.", Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                list.forEach { c -> Text(c.name + "\n" + c.text.lines().take(6).joinToString("\n"), Modifier.padding(16.dp, 4.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            }
        }
        is Ui.Err -> Text(s.msg, Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.error)
        else -> LinearProgressIndicator(Modifier.padding(horizontal = 16.dp).fillMaxWidth())
    }
}

@Composable
fun AchievementsScreen(nav: NavHostController) {
    val net = App.inst.net
    val r = rememberLoader("stats") { net.get<Stats>("/stats") }
    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(verticalAlignment = Alignment.CenterVertically) { IconButton(onClick = { nav.popBackStack() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Atrás") }; Text("Logros y racha", style = MaterialTheme.typography.headlineSmall) }
        r.Show { s ->
            LazyVerticalGrid(GridCells.Fixed(2), contentPadding = PaddingValues(16.dp), horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                item(span = { GridItemSpan(2) }) {
                    Card(Modifier.fillMaxWidth(), shape = RoundedCornerShape(20.dp), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text("Nivel ${s.level}", style = MaterialTheme.typography.headlineSmall, modifier = Modifier.weight(1f))
                                Text("🔥 ${s.streak} días", style = MaterialTheme.typography.titleMedium)
                            }
                            LinearProgressIndicator(progress = { (s.xp.toFloat() / s.nextXp.coerceAtLeast(1)).coerceIn(0f, 1f) }, Modifier.fillMaxWidth().height(10.dp).clip(RoundedCornerShape(99.dp)))
                            Text("${s.xp} / ${s.nextXp} XP · 10 XP por capítulo · mejor racha ${s.bestStreak} días", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
                items(s.badges) { b ->
                    Card(Modifier.fillMaxWidth().alpha(if (b.done) 1f else 0.5f), shape = RoundedCornerShape(18.dp),
                        colors = CardDefaults.cardColors(containerColor = if (b.done) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainer)) {
                        Column(Modifier.padding(14.dp).fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                            Text(if (b.done) b.icon else "🔒", style = MaterialTheme.typography.displaySmall)
                            Text(b.name, style = MaterialTheme.typography.titleSmall, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                            Text(if (b.done) b.desc else "${b.have} / ${b.target}", style = MaterialTheme.typography.bodySmall, textAlign = androidx.compose.ui.text.style.TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }
    }
}
