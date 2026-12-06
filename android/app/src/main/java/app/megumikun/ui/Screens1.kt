package app.megumikun.ui

import androidx.compose.foundation.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.lazy.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.foundation.clickable
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.navigation.NavHostController
import app.megumikun.App
import app.megumikun.go
import app.megumikun.data.*
import kotlinx.coroutines.launch

// ---------------- acceso ----------------
@Composable
fun ServerScreen(done: () -> Unit) {
    val net = App.inst.net
    var url by remember { mutableStateOf(net.base.ifEmpty { Net.DEFAULT_SERVER }) }
    var err by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Color0, Violet.copy(alpha = .25f), Color0)))) {
        Column(Modifier.align(Alignment.Center).padding(28.dp).fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
            Text("Yomikaze", style = MaterialTheme.typography.headlineMedium, color = Violet)
            Text("Tu biblioteca de manga, en tu bolsillo", color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 4.dp, bottom = 28.dp))
            OutlinedTextField(url, { url = it }, label = { Text("Dirección del servidor") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), shape = RoundedCornerShape(16.dp), isError = err != null, supportingText = { Text(err ?: "Predeterminado: ${Net.DEFAULT_SERVER}") })
            Spacer(Modifier.height(16.dp))
            Button(onClick = {
                busy = true; err = null
                scope.launch {
                    try { net.connect(url); done() } catch (e: ApiError) { err = e.message }
                    busy = false
                }
            }, enabled = !busy && url.isNotBlank(), modifier = Modifier.fillMaxWidth().height(52.dp), shape = RoundedCornerShape(16.dp)) { Text(if (busy) "Conectando…" else "Conectar") }
        }
    }
}
private val Color0 = Ink

@Composable
fun LoginScreen(onChangeServer: () -> Unit, done: () -> Unit) {
    val net = App.inst.net
    var register by remember { mutableStateOf(false) }
    var u by remember { mutableStateOf("") }; var p by remember { mutableStateOf("") }; var p2 by remember { mutableStateOf("") }
    var lang by remember { mutableStateOf("") }; var langOpen by remember { mutableStateOf(false) }
    var showPw by remember { mutableStateOf(false) }
    var supportOpen by remember { mutableStateOf(false) }
    if (supportOpen) SupportDialog("") { supportOpen = false }
    var forgotOpen by remember { mutableStateOf(false) }; var forgotWho by remember { mutableStateOf("") }; var forgotMsg by remember { mutableStateOf<String?>(null) }; var forgotBusy by remember { mutableStateOf(false) }
    var err by remember { mutableStateOf<String?>(null) }; var netFail by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }; var sent by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    var human by remember { mutableStateOf<Pair<String, String>?>(null) }; var humanBusy by remember { mutableStateOf(false) }; var hp by remember { mutableStateOf("") }
    var verify by remember { mutableStateOf(false) }; var email by remember { mutableStateOf("") }; var resent by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) { runCatching { verify = net.get<StatusResp>("/status").emailVerification } }
    LaunchedEffect(register) { if (register && human == null && !humanBusy) { humanBusy = true; human = try { net.solveCaptcha() } catch (e: Exception) { null }; humanBusy = false } }
    val langs = listOf("es" to "🇪🇸 Español (España)", "es-la" to "🇲🇽 Español (Latam)", "en" to "🇬🇧 English", "pt-br" to "🇧🇷 Português (BR)", "pt" to "🇵🇹 Português", "fr" to "🇫🇷 Français", "it" to "🇮🇹 Italiano", "ja" to "🇯🇵 日本語")
    if (forgotOpen) AlertDialog(onDismissRequest = { forgotOpen = false }, title = { Text("Recuperar contraseña") },
        text = { Column {
            Text("Escribe tu correo (o usuario) y te enviaremos un enlace para elegir una contraseña nueva.", style = MaterialTheme.typography.bodyMedium)
            OutlinedTextField(forgotWho, { forgotWho = it }, singleLine = true, label = { Text("Correo o usuario") }, modifier = Modifier.fillMaxWidth().padding(top = 10.dp))
            forgotMsg?.let { Text(it, Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodySmall) }
        } },
        confirmButton = { TextButton(enabled = !forgotBusy && forgotWho.isNotBlank(), onClick = { forgotBusy = true; scope.launch { forgotMsg = try { net.forgotPassword(forgotWho); "Si existe una cuenta con ese dato, te enviamos un correo (vale 1 hora). Si no lo ves, busca en Spam / Correo no deseado y márcalo como «No es spam»." } catch (e: ApiError) { e.message }; forgotBusy = false } }) { Text(if (forgotBusy) "Enviando…" else "Enviar enlace") } },
        dismissButton = { TextButton(onClick = { forgotOpen = false }) { Text("Cerrar") } })
    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Ink, Pink.copy(alpha = .18f), Ink)))) {
        Column(Modifier.align(Alignment.Center).padding(28.dp).fillMaxWidth().verticalScroll(rememberScrollState()), horizontalAlignment = Alignment.CenterHorizontally) {
            if (sent) {
                Text("Solicitud enviada", style = MaterialTheme.typography.headlineMedium)
                Text(if (verify) "Te enviamos un correo a ${email.trim()}. Abre el enlace para activar tu cuenta y luego inicia sesión." else "Podrás iniciar sesión cuando un administrador apruebe tu cuenta.", Modifier.padding(vertical = 16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (verify) SpamNote()
                if (verify) {
                    Spacer(Modifier.height(10.dp))
                    OutlinedButton(onClick = { scope.launch { resent = try { net.resendVerification(u.trim(), p); "Correo reenviado" } catch (e: ApiError) { e.message } } }, Modifier.fillMaxWidth().height(48.dp), shape = RoundedCornerShape(16.dp)) { Text(resent ?: "Reenviar correo") }
                    Spacer(Modifier.height(10.dp))
                }
                Button(onClick = { sent = false; register = false; p = ""; p2 = ""; resent = null }, Modifier.fillMaxWidth().height(52.dp), shape = RoundedCornerShape(16.dp)) { Text("Ir al inicio de sesión") }
                return@Column
            }
            Text(if (register) "Solicitar una cuenta" else "Iniciar sesión", style = MaterialTheme.typography.headlineMedium)
            Text(if (register) (if (verify) "Te enviaremos un correo para confirmar tu cuenta; al abrir el enlace queda activada al instante." else "Un administrador revisará tu solicitud antes de que puedas entrar.") else net.base, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(bottom = 20.dp), style = MaterialTheme.typography.bodySmall)
            OutlinedTextField(u, { u = it }, label = { Text("Usuario") }, singleLine = true, modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp))
            Spacer(Modifier.height(10.dp))
            OutlinedTextField(p, { p = it }, label = { Text("Contraseña") }, singleLine = true, visualTransformation = if (showPw) androidx.compose.ui.text.input.VisualTransformation.None else PasswordVisualTransformation(), trailingIcon = { IconButton(onClick = { showPw = !showPw }) { Icon(if (showPw) Icons.Default.VisibilityOff else Icons.Default.Visibility, if (showPw) "Ocultar contraseña" else "Mostrar contraseña") } }, modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp),
                supportingText = { if (register) Text("Mínimo 8 caracteres") })
            if (register) {
                Spacer(Modifier.height(10.dp))
                OutlinedTextField(p2, { p2 = it }, label = { Text("Repite la contraseña") }, singleLine = true, visualTransformation = if (showPw) androidx.compose.ui.text.input.VisualTransformation.None else PasswordVisualTransformation(), trailingIcon = { IconButton(onClick = { showPw = !showPw }) { Icon(if (showPw) Icons.Default.VisibilityOff else Icons.Default.Visibility, if (showPw) "Ocultar contraseña" else "Mostrar contraseña") } }, modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp))
                if (verify) {
                    Spacer(Modifier.height(10.dp))
                    OutlinedTextField(email, { email = it }, label = { Text("Correo electrónico") }, singleLine = true, modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp),
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Email))
                }
                Spacer(Modifier.height(10.dp))
                Box(Modifier.fillMaxWidth()) {
                    OutlinedTextField(langs.firstOrNull { it.first == lang }?.second ?: "", {}, readOnly = true, label = { Text("Idioma de lectura") }, placeholder = { Text("Selecciona tu idioma") }, modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp),
                        trailingIcon = { Icon(Icons.Default.ArrowDropDown, null) })
                    Box(Modifier.matchParentSize().clickable { langOpen = true })
                    DropdownMenu(langOpen, { langOpen = false }) { langs.forEach { (c, n) -> DropdownMenuItem(text = { Text(n) }, onClick = { lang = c; langOpen = false }) } }
                }
            }
            if (register && verify) { Spacer(Modifier.height(10.dp)); SpamNote() }
            err?.let { Text(it, Modifier.padding(top = 8.dp), color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
            Spacer(Modifier.height(14.dp))
            Button(onClick = {
                err = null; netFail = false
                if (register && p != p2) { err = "Las contraseñas no coinciden"; return@Button }
                if (register && p.length < 8) { err = "La contraseña debe tener al menos 8 caracteres"; return@Button }
                if (register && lang.isEmpty()) { err = "Selecciona tu idioma"; return@Button }
                if (register && verify && !email.contains("@")) { err = "Escribe un correo válido"; return@Button }
                busy = true
                scope.launch { try { if (register) { val cap = human ?: net.solveCaptcha(); human = null; try { net.register(u.trim(), p, lang, email, cap); sent = true } finally { launch { humanBusy = true; human = try { net.solveCaptcha() } catch (e: Exception) { null }; humanBusy = false } } } else { net.login(u.trim(), p); done() } } catch (e: ApiError) { err = e.message; netFail = e.offline }; busy = false }
            }, enabled = !busy && u.isNotBlank() && p.isNotBlank(), modifier = Modifier.fillMaxWidth().height(52.dp), shape = RoundedCornerShape(16.dp)) {
                Text(if (busy) "Enviando…" else if (register) "Enviar solicitud" else "Entrar")
            }
            if (!register) TextButton(onClick = { forgotOpen = true; forgotMsg = null }) { Text("¿Olvidaste tu contraseña?") }
            TextButton(onClick = { supportOpen = true }) { Text("Necesito ayuda") }
            TextButton(onClick = { register = !register; err = null }) { Text(if (register) "Ya tengo cuenta" else "Registrarme") }
            // solo si el servidor no responde: evita quedarse atrapado con una dirección equivocada
            if (netFail) TextButton(onClick = onChangeServer) { Text("No hay conexión · revisar dirección del servidor") }
        }
    }
}

// ---------------- biblioteca ----------------
@Composable
fun LibraryScreen(nav: NavHostController) {
    val net = App.inst.net
    val sp = remember { App.inst.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE) }
    var zone by remember { mutableStateOf(sp.getString("libZone", "normal")!!) }
    val lib = rememberCachedLoader("lib$zone", kotlinx.serialization.builtins.ListSerializer(Manga.serializer())) { net.get<ListResp>("/library?zone=$zone").items }
    val cols = rememberCachedLoader("cols", kotlinx.serialization.builtins.ListSerializer(app.megumikun.data.Collection.serializer())) { net.get<CollectionsResp>("/collections").collections }
    var q by remember { mutableStateOf("") }
    var shelf by remember { mutableStateOf(sp.getString("libShelf", "all")!!) }
    var sort by remember { mutableStateOf(sp.getString("libSort", "recent")!!) }
    var col by remember { mutableLongStateOf(0L) }
    var sortOpen by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val shelves = listOf("all" to "Todos", "reading" to "Leyendo", "plan" to "Por leer", "paused" to "En pausa", "completed" to "Leídos", "dropped" to "Abandonados")
    val sorts = listOf("recent" to "Última lectura", "title" to "Título", "unread" to "Sin leer", "progress" to "Progreso", "source" to "Fuente")
    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(Modifier.padding(start = 20.dp, end = 8.dp, top = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("Biblioteca", Modifier.weight(1f), style = MaterialTheme.typography.headlineMedium)
            IconButton(onClick = { scope.launch { runCatching { net.send("POST", "/library/refresh") } } }) { Icon(Icons.Default.Refresh, "Buscar capítulos nuevos") }
        }
        Row(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            FilterChip(zone == "normal", { zone = "normal"; sp.edit().putString("libZone", "normal").apply() }, label = { Text("Normal") })
            if (Prefs2.adult.value || zone == "adult") FilterChip(zone == "adult", { zone = "adult"; sp.edit().putString("libZone", "adult").apply() }, label = { Text("+18") })
        }
        Row(Modifier.padding(16.dp, 8.dp), verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(q, { q = it }, placeholder = { Text("Filtrar tu biblioteca") }, leadingIcon = { Icon(Icons.Default.Search, null) }, singleLine = true, modifier = Modifier.weight(1f), shape = RoundedCornerShape(50))
            Box { IconButton(onClick = { sortOpen = true }) { Icon(Icons.Default.SwapVert, "Ordenar") }
                DropdownMenu(sortOpen, { sortOpen = false }) { sorts.forEach { (k, l) -> DropdownMenuItem(text = { Text(l) }, leadingIcon = { if (sort == k) Icon(Icons.Default.Check, null) }, onClick = { sort = k; sp.edit().putString("libSort", k).apply(); sortOpen = false }) } } }
        }
        lib.Show { all ->
            val colIds = (cols.state as? Ui.Ok)?.v?.firstOrNull { it.id == col }?.mangaIds
            val count = { k: String -> if (k == "all") all.size else all.count { it.shelf == k } }
            LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                items(shelves.filter { (k, _) -> k == "all" || count(k) > 0 || shelf == k }) { (k, l) -> FilterChip(shelf == k, { shelf = k; sp.edit().putString("libShelf", k).apply() }, label = { Text("$l  ${count(k)}") }) }
                items((cols.state as? Ui.Ok)?.v ?: emptyList()) { c -> FilterChip(col == c.id, { col = if (col == c.id) 0 else c.id }, leadingIcon = { Icon(Icons.Default.Folder, null, Modifier.size(18.dp)) }, label = { Text("${c.name}  ${c.count}") }) }
            }
            fun pct(m: Manga) = if (m.total > 0) m.readCount * 100 / m.total else 0
            val list = all.filter { searchMatches(it.title, q) && (shelf == "all" || it.shelf == shelf) && (colIds == null || it.id in colIds) }.let { l ->
                when (sort) { "title" -> l.sortedBy { it.title.lowercase() }; "unread" -> l.sortedWith(compareByDescending<Manga> { it.unread }.thenBy { it.title.lowercase() })
                    "progress" -> l.sortedWith(compareByDescending<Manga> { pct(it) }.thenBy { it.title.lowercase() }); "source" -> l.sortedWith(compareBy<Manga> { it.sourceName }.thenBy { it.title.lowercase() })
                    else -> l.sortedWith(compareByDescending<Manga> { it.lastReadAt }.thenBy { it.title.lowercase() }) } }
            if (list.isEmpty()) EmptyBox("Sin resultados", if (shelf != "all" && q.isBlank()) "No hay mangas en este estado." else "Ningún manga coincide con el filtro.")
            else PosterGrid(list, nav) { m -> if (m.unread > 0) "${m.unread}" else null }
        }
    }
}

@Composable
fun PosterGrid(list: List<Manga>, nav: NavHostController, state: LazyGridState = rememberLazyGridState(), footer: (@Composable () -> Unit)? = null, badge: (Manga) -> String? = { null }) {
    LazyVerticalGrid(GridCells.Adaptive(App.inst.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE).getInt("coverDp", 112).dp), Modifier.fillMaxSize(), state, contentPadding = PaddingValues(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        items(list, key = { it.id }) { m -> Poster(m, badge = badge(m)) { nav.navigate("manga/${m.id}") } }
        if (footer != null) item(span = { GridItemSpan(maxLineSpan) }) { footer() }
    }
}

// ---------------- descargas ----------------
@Composable
fun DownloadsScreen(nav: NavHostController) {
    val app = App.inst
    val phone by app.offline.items.collectAsState()
    val prog by app.offline.progress.collectAsState()
    val srv = rememberLoader("dl-srv") { app.net.get<DownloadsResp>("/downloads") }
    var tab by remember { mutableIntStateOf(0) }
    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Text("Descargas", Modifier.padding(start = 20.dp, top = 12.dp), style = MaterialTheme.typography.headlineMedium)
        TabRow(tab, containerColor = androidx.compose.ui.graphics.Color.Transparent) {
            Tab(tab == 0, { tab = 0 }, text = { Text("En el teléfono") }); Tab(tab == 1, { tab = 1 }, text = { Text("En el servidor") })
        }
        if (tab == 0) {
            if (phone.isEmpty() && prog.isEmpty()) EmptyBox("Nada descargado en el teléfono", "Abre un manga y descarga capítulos para leerlos sin conexión.")
            else LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                item { Text("${phone.size} capítulo(s) · ${fmtBytes(app.offline.totalBytes())}", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.labelMedium) }
                prog.forEach { (id, p) -> item(key = "p$id") { Card(Modifier.fillMaxWidth()) { Column(Modifier.padding(12.dp)) { Text("Descargando…"); LinearProgressIndicator(progress = { p }, Modifier.fillMaxWidth().padding(top = 8.dp)) } } } }
                phone.groupBy { it.manga.id }.forEach { (mid, chs) ->
                    item(key = "m$mid") {
                        Card(Modifier.fillMaxWidth().clickable { nav.navigate("manga/$mid") }, colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
                            Row(Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                                CoverImg(mid, chs.first().manga.cover, Modifier.size(56.dp, 80.dp).clip(RoundedCornerShape(10.dp)))
                                Column(Modifier.padding(start = 12.dp).weight(1f)) {
                                    Text(chs.first().manga.title, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                    Text("${chs.size} capítulo(s) · ${fmtBytes(chs.sumOf { it.bytes })}", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
                                }
                                IconButton(onClick = { chs.forEach { app.offline.remove(it.chapter.id) } }) { Icon(Icons.Default.DeleteOutline, "Borrar del teléfono") }
                            }
                        }
                    }
                }
            }
        } else srv.Show { r ->
            if (r.items.isEmpty()) EmptyBox("El servidor no tiene descargas") else
            LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                item { Text("${r.items.size} manga(s) · ${fmtBytes(r.bytes)} en el servidor", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.labelMedium) }
                items(r.items, key = { it.manga.id }) { d ->
                    Card(Modifier.fillMaxWidth().clickable { nav.navigate("manga/${d.manga.id}") }, colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
                        Row(Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                            Cover(d.manga, Modifier.size(56.dp, 80.dp).clip(RoundedCornerShape(10.dp)))
                            Column(Modifier.padding(start = 12.dp)) {
                                Text(d.manga.title, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                Text("${d.chapters.size} capítulo(s) en el servidor", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
            }
        }
    }
}


// ---------------- verificación de correo ----------------
/** Bloquea la app hasta que la cuenta tiene un correo verificado (igual que en la web). */
@Composable
fun EmailGateScreen(username: String, currentEmail: String, onRecheck: () -> Unit, onLogout: () -> Unit) {
    val net = App.inst.net
    var email by remember { mutableStateOf(currentEmail) }
    var pass by remember { mutableStateOf("") }
    var msg by remember { mutableStateOf<String?>(null) }
    var err by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Ink, Violet.copy(alpha = .25f), Ink)))) {
        Column(Modifier.align(Alignment.Center).padding(28.dp).fillMaxWidth().verticalScroll(rememberScrollState()), horizontalAlignment = Alignment.CenterHorizontally) {
            Text("Verifica tu correo", style = MaterialTheme.typography.headlineMedium, color = Violet)
            Text("Hola $username. Para seguir usando tu cuenta necesitas un correo verificado: así podrás recuperar tu contraseña y proteger tu cuenta.",
                Modifier.padding(top = 8.dp, bottom = 16.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
            OutlinedTextField(email, { email = it }, label = { Text("Correo electrónico") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), shape = RoundedCornerShape(16.dp))
            Spacer(Modifier.height(10.dp))
            OutlinedTextField(pass, { pass = it }, label = { Text("Tu contraseña (para confirmar que eres tú)") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                visualTransformation = androidx.compose.ui.text.input.PasswordVisualTransformation(), shape = RoundedCornerShape(16.dp))
            err?.let { Text(it, Modifier.padding(top = 8.dp), color = MaterialTheme.colorScheme.error) }
            msg?.let { Text(it, Modifier.padding(top = 8.dp), color = MaterialTheme.colorScheme.primary) }
            Spacer(Modifier.height(14.dp))
            Button(onClick = {
                busy = true; err = null; msg = null
                scope.launch {
                    try { net.changeEmail(email, pass); pass = ""; msg = "Te enviamos un enlace a ${email.trim()}. Ábrelo y vuelve aquí. Si no lo ves, revisa Spam." } catch (e: ApiError) { err = e.message }
                    busy = false
                }
            }, enabled = !busy && email.isNotBlank() && pass.isNotBlank(), modifier = Modifier.fillMaxWidth().height(52.dp), shape = RoundedCornerShape(16.dp)) {
                Text(if (busy) "Enviando…" else "Enviar enlace de verificación")
            }
            Spacer(Modifier.height(8.dp))
            OutlinedButton(onClick = onRecheck, modifier = Modifier.fillMaxWidth().height(48.dp), shape = RoundedCornerShape(16.dp)) { Text("Ya lo verifiqué") }
            if (currentEmail.isNotBlank()) TextButton(onClick = { scope.launch { try { net.resendMyEmail(); msg = "Enlace reenviado a $currentEmail" } catch (e: ApiError) { err = e.message } } }) { Text("Reenviar enlace a $currentEmail") }
            TextButton(onClick = onLogout) { Text("Cerrar sesión") }
        }
    }
}
