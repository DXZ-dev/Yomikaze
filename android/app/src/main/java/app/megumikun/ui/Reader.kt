package app.megumikun.ui

import android.app.Activity
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.*
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.positionChanged
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntSize
import kotlinx.coroutines.launch
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.navigation.NavHostController
import app.megumikun.App
import app.megumikun.data.*
import coil3.compose.SubcomposeAsyncImage
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** Un capítulo cargado dentro del lector continuo. */
private class Seg(val ci: ChapterInfo, val files: List<java.io.File>, val n: Int)

/** Información del capítulo: del teléfono si está descargado (vecinos = capítulos guardados), si no del servidor. */
private suspend fun loadInfo(id: Long, offline: List<OfflineChapter>): ChapterInfo {
    val local = offline.firstOrNull { it.chapter.id == id }
    if (local != null) {
        val mine = offline.filter { it.manga.id == local.manga.id }.sortedBy { it.chapter.number }
        val i = mine.indexOfFirst { it.chapter.id == id }
        return ChapterInfo(local.chapter, local.manga, prev = mine.getOrNull(i - 1)?.chapter?.id ?: 0, next = mine.getOrNull(i + 1)?.chapter?.id ?: 0, count = local.pages)
    }
    return App.inst.net.get<ChapterInfo>("/chapters/$id")
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun ReaderScreen(nav: NavHostController, chapterId: Long) {
    val app = App.inst; val net = app.net
    val ctx = LocalContext.current
    val sp = remember { ctx.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE) }
    val gMode = remember { sp.getString("readerMode", "webtoon")!! }
    val gRtl = remember { sp.getBoolean("rtl", true) }
    val offline by app.offline.items.collectAsState()

    val info = rememberLoader("rd$chapterId") { loadInfo(chapterId, offline) }
    var ui by remember { mutableStateOf(true) }
    var bright by remember { mutableFloatStateOf(sp.getFloat("brightness", 0f)) }
    var brightShown by remember { mutableStateOf(false) }
    var filt by remember { mutableIntStateOf(sp.getInt("readerFilter", 0)) }   // 0 sin filtro, 1 cálido, 2 sepia, 3 noche
    var auto by remember { mutableIntStateOf(0) }                             // autoscroll: 0 apagado, 1 lento, 2 normal, 3 rápido
    var tick by remember { mutableIntStateOf(0) }       // se incrementa al usar los controles: reinicia la cuenta atrás
    var menuOpen by remember { mutableStateOf(false) }
    BrightnessEffect(bright)
    // los controles se esconden solos a los 3 s para no estorbar la lectura
    LaunchedEffect(ui, tick, menuOpen) { if (ui && !menuOpen) { delay(3000); ui = false } }
    LaunchedEffect(brightShown, bright) { if (brightShown) { delay(900); brightShown = false } }
    fun setBright(v: Float) { bright = v.coerceIn(0.05f, 1f); sp.edit().putFloat("brightness", bright).apply() }
    val view = androidx.compose.ui.platform.LocalView.current
    DisposableEffect(ui) {
        val w = (ctx as Activity).window
        val c = WindowCompat.getInsetsController(w, view)
        if (ui) c.show(WindowInsetsCompat.Type.systemBars()) else { c.hide(WindowInsetsCompat.Type.systemBars()); c.systemBarsBehavior = androidx.core.view.WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE }
        view.keepScreenOn = true
        onDispose { c.show(WindowInsetsCompat.Type.systemBars()); view.keepScreenOn = false }
    }
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        // gesto de brillo: desliza arriba/abajo por el borde izquierdo
        info.Show { ci ->
            if (ci.error != null || ci.count == 0) { Centered { Text(ci.error ?: "Este capítulo no tiene páginas", color = Color.White); Spacer(Modifier.height(12.dp)); FilledTonalButton(onClick = { nav.popBackStack() }) { Text("Volver") } }; return@Show }
            // ajustes recordados por manga (modo, dirección y zoom del modo vertical); si no hay, valen los generales
            val mid = ci.manga.id
            var mode by remember(mid) { mutableStateOf(sp.getString("rm_$mid", null) ?: gMode) }
            var rtl by remember(mid) { mutableStateOf(if (sp.contains("rd_$mid")) sp.getBoolean("rd_$mid", gRtl) else gRtl) }
            var menu by remember { mutableStateOf(false) }

            // lectura continua: los capítulos siguientes se cargan por detrás y se enganchan al final sin cortar el scroll
            val segs = remember(chapterId) { mutableStateListOf<Seg>() }
            fun mk(c: ChapterInfo): Seg {
                val f = if (offline.any { it.chapter.id == c.chapter.id }) app.offline.pageFiles(c.chapter.id) else emptyList()
                return Seg(c, f, if (f.isNotEmpty()) f.size else c.count)
            }
            if (segs.isEmpty()) segs.add(mk(ci))
            var noMore by remember(chapterId) { mutableStateOf(false) }
            var loadingNext by remember(chapterId) { mutableStateOf(false) }
            val total = segs.sumOf { it.n }
            fun segStart(i: Int) = segs.take(i).sumOf { it.n }
            fun locate(flat: Int): Pair<Int, Int> { var acc = 0; segs.forEachIndexed { i, sg -> if (flat < acc + sg.n) return i to flat - acc; acc += sg.n }; return segs.lastIndex to segs.last().n - 1 }
            fun model(sg: Seg, i: Int): Any = if (sg.files.isNotEmpty()) sg.files[i] else "${net.base}/api/chapters/${sg.ci.chapter.id}/pages/$i?reader=1"

            var flat by remember(chapterId) { mutableIntStateOf(ci.chapter.page.coerceIn(0, segs[0].n - 1)) }
            val (curSeg, curPage) = locate(flat.coerceIn(0, total - 1))
            val cur = segs[curSeg]
            val sent = remember(chapterId) { mutableSetOf<Long>() }
            // guardado de progreso del capítulo que se está viendo (con retardo para no saturar al servidor)
            LaunchedEffect(cur.ci.chapter.id, curPage) {
                delay(800)
                runCatching { net.send("PUT", "/chapters/${cur.ci.chapter.id}/progress", buildJsonObject { put("page", curPage); put("read", curPage >= cur.n - 1) }) }
            }
            // al pasar a un capítulo posterior, los anteriores quedan leídos
            LaunchedEffect(curSeg) {
                for (k in 0 until curSeg) { val id = segs[k].ci.chapter.id; if (sent.add(id)) runCatching { net.send("PUT", "/chapters/$id/progress", buildJsonObject { put("page", segs[k].n - 1); put("read", true) }) } }
            }
            // precarga del siguiente cuando faltan pocas páginas
            LaunchedEffect(flat, segs.size, noMore) {
                val last = segs.last().ci
                if (!noMore && !loadingNext && last.next > 0 && total - flat <= 5) {
                    loadingNext = true
                    try {
                        val nx = loadInfo(last.next, app.offline.items.value)
                        if (nx.error != null || nx.count == 0) noMore = true else segs.add(mk(nx))
                    } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) { noMore = true }
                    loadingNext = false
                }
            }
            val hasMore = segs.last().ci.next > 0 && !noMore

            if (mode == "paged") {
                val ps = rememberPagerState(initialPage = flat) { total + 1 } // la última "página" es la tarjeta de fin
                val sc = rememberCoroutineScope()
                var zoomed by remember { mutableStateOf(false) }
                LaunchedEffect(ps) { snapshotFlow { ps.currentPage }.distinctUntilChanged().collect { flat = it.coerceAtMost(segs.sumOf { s -> s.n } - 1) } }
                HorizontalPager(ps, Modifier.fillMaxSize(), reverseLayout = rtl, beyondViewportPageCount = 1, userScrollEnabled = !zoomed) { i ->
                    if (i >= total) Box(Modifier.fillMaxSize(), Alignment.Center) { if (hasMore) CircularProgressIndicator(color = Violet) else EndCard(segs.last().ci, nav) }
                    else {
                        val (si, pi) = locate(i)
                        ZoomPage(onZoom = { zoomed = it }, onTap = { frac ->
                            val dir = if (frac < 0.28f) -1 else if (frac > 0.72f) 1 else 0
                            if (dir == 0) ui = !ui else sc.launch { ps.animateScrollToPage((ps.currentPage + if (rtl) -dir else dir).coerceIn(0, total)) }
                        }) { PageImage(model(segs[si], pi), ContentScale.Fit, Modifier.fillMaxSize()) }
                    }
                }
                SliderBar(ui, curPage, cur.n, rtl) { pending = segStart(curSeg) + it; tick++ }
                LaunchedEffect(pending) { pending?.let { ps.scrollToPage(it); pending = null } }
            } else {
                // posición en la lista: cada capítulo (salvo el primero) lleva una cabecera antes de sus páginas
                fun listStart(i: Int) = (0 until i).sumOf { segs[it].n + (if (it > 0) 1 else 0) } + (if (i > 0) 1 else 0)
                fun fromList(idx: Int): Int { var acc = 0; segs.forEachIndexed { i, sg -> val st = acc + (if (i > 0) 1 else 0); if (idx < st + sg.n) return segStart(i) + (idx - st).coerceAtLeast(0); acc = st + sg.n }; return total - 1 }
                val ls = rememberLazyListState(initialFirstVisibleItemIndex = flat)
                LaunchedEffect(ls) { snapshotFlow { ls.firstVisibleItemIndex }.distinctUntilChanged().collect { flat = fromList(it) } }
                LaunchedEffect(auto) { if (auto > 0) { ui = false; while (true) { androidx.compose.runtime.withFrameNanos { }; ls.scrollBy(auto * 1.4f) } } }
                var zs by remember(mid) { mutableFloatStateOf(sp.getFloat("zoom_$mid", 1f)) }
                LaunchedEffect(zs) { sp.edit().putFloat("zoom_$mid", zs).apply() }
                var zx by remember { mutableFloatStateOf(0f) }; var zw by remember { mutableIntStateOf(0) }
                Box(Modifier.fillMaxSize().onSizeChanged { zw = it.width }
                    .pointerInput(Unit) { detectTapGestures(onDoubleTap = { if (zs > 1f) { zs = 1f; zx = 0f } else zs = 2f }, onTap = { ui = !ui }) }
                    .pointerInput(Unit) {
                        awaitEachGesture {
                            awaitFirstDown(requireUnconsumed = false)
                            do {
                                val ev = awaitPointerEvent()
                                if (ev.changes.size > 1) { zs = (zs * ev.calculateZoom()).coerceIn(1f, 4f); ev.changes.forEach { if (it.positionChanged()) it.consume() } }
                                if (zs > 1f) { val mx = zw * (zs - 1) / 2; zx = (zx + ev.calculatePan().x).coerceIn(-mx, mx) } else zx = 0f // el arrastre vertical lo sigue gestionando la lista
                            } while (ev.changes.any { it.pressed })
                        }
                    }
                    .graphicsLayer { scaleX = zs; scaleY = zs; translationX = zx }) {
                    LazyColumn(Modifier.fillMaxSize(), ls) {
                        segs.forEachIndexed { si, sg ->
                            if (si > 0) item(key = "h${sg.ci.chapter.id}") {
                                Text("Capítulo ${fmtNum(sg.ci.chapter.number)}", color = Color.White, style = MaterialTheme.typography.titleMedium, modifier = Modifier.fillMaxWidth().background(Color(0xFF14141F)).padding(20.dp))
                            }
                            items(sg.n, key = { "p${sg.ci.chapter.id}_$it" }) { i -> PageImage(model(sg, i), ContentScale.FillWidth, Modifier.fillMaxWidth(), webtoon = true) }
                        }
                        item(key = "end") { if (hasMore) Box(Modifier.fillMaxWidth().padding(32.dp), Alignment.Center) { CircularProgressIndicator(color = Violet) } else EndCard(segs.last().ci, nav) }
                    }
                }
                SliderBar(ui, curPage, cur.n, false) { pending = listStart(curSeg) + it; tick++ }
                LaunchedEffect(pending) { pending?.let { ls.scrollToItem(it); pending = null } }
            }
            // línea fina de avance, siempre visible mientras lees (la barra completa sale al tocar el centro)
            if (!ui) Box(Modifier.fillMaxSize(), Alignment.BottomCenter) {
                LinearProgressIndicator(progress = { (curPage + 1f) / cur.n.coerceAtLeast(1) }, Modifier.fillMaxWidth().height(2.dp), color = Violet.copy(alpha = .85f), trackColor = Color.Transparent)
            }
            // barra superior
            AnimatedUi(ui, Alignment.TopCenter) {
                Row(Modifier.fillMaxWidth().background(Brush.verticalGradient(listOf(Color(0xCC000000), Color.Transparent))).statusBarsPadding().padding(4.dp), verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = { nav.popBackStack() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Atrás", tint = Color.White) }
                    Column(Modifier.weight(1f)) {
                        Text(cur.ci.manga.title, color = Color.White, maxLines = 1, style = MaterialTheme.typography.titleMedium, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                        Text("Capítulo ${fmtNum(cur.ci.chapter.number)}" + if (cur.files.isNotEmpty()) " · sin conexión" else "", color = Color(0xFFCCCCCC), style = MaterialTheme.typography.bodySmall)
                    }
                    Box {
                        IconButton(onClick = { menuOpen = true }) { Icon(Icons.Default.BrightnessMedium, "Brillo", tint = Color.White) }
                        DropdownMenu(menuOpen, { menuOpen = false }) {
                            Column(Modifier.width(240.dp).padding(horizontal = 16.dp)) {
                                Text("Brillo", style = MaterialTheme.typography.labelLarge)
                                Slider(value = if (bright <= 0f) 0.5f else bright, onValueChange = { setBright(it) }, valueRange = 0.05f..1f)
                                TextButton(onClick = { bright = 0f; sp.edit().putFloat("brightness", 0f).apply() }) { Text("Automático") }
                            }
                        }
                    }
                    Box {
                        IconButton(onClick = { menu = true }) { Icon(Icons.Default.Tune, "Ajustes de lectura", tint = Color.White) }
                        DropdownMenu(menu, { menu = false }) {
                            DropdownMenuItem(text = { Text(if (mode == "paged") "Cambiar a modo vertical" else "Cambiar a modo páginas") }, onClick = { mode = if (mode == "paged") "webtoon" else "paged"; sp.edit().putString("rm_$mid", mode).apply(); menu = false })
                            if (mode == "paged") DropdownMenuItem(text = { Text(if (rtl) "Leer de izquierda a derecha" else "Leer de derecha a izquierda") }, onClick = { rtl = !rtl; sp.edit().putBoolean("rd_$mid", rtl).apply(); menu = false })
                            if (mode != "paged") DropdownMenuItem(text = { Text("Autoscroll: " + listOf("apagado", "lento", "normal", "rápido")[auto]) }, onClick = { auto = (auto + 1) % 4; menu = false })
                            DropdownMenuItem(text = { Text("Filtro de color: " + listOf("ninguno", "cálido", "sepia", "noche")[filt]) }, onClick = { filt = (filt + 1) % 4; sp.edit().putInt("readerFilter", filt).apply(); menu = false })
                            DropdownMenuItem(text = { Text("Usar ajustes generales") }, onClick = { sp.edit().remove("rm_$mid").remove("rd_$mid").remove("zoom_$mid").apply(); mode = gMode; rtl = gRtl; menu = false })
                        }
                    }
                    cur.ci.prev.takeIf { it > 0 }?.let { p -> IconButton(onClick = { nav.navigate("reader/$p") { popUpTo("reader/$chapterId") { inclusive = true } } }) { Icon(Icons.Default.SkipPrevious, "Anterior", tint = Color.White) } }
                    cur.ci.next.takeIf { it > 0 }?.let { x -> IconButton(onClick = { nav.navigate("reader/$x") { popUpTo("reader/$chapterId") { inclusive = true } } }) { Icon(Icons.Default.SkipNext, "Siguiente", tint = Color.White) } }
                }
            }
        }
        // filtro de color sobre la página (no intercepta toques)
        if (filt > 0) Box(Modifier.fillMaxSize().background(when (filt) { 1 -> Color(0x33FF9A3C); 2 -> Color(0x4D8B5A2B); else -> Color(0x59000000) }))
        // el autoscroll se detiene con un toque largo o desde el menú
        if (auto > 0) Surface(Modifier.align(Alignment.BottomEnd).padding(16.dp), shape = androidx.compose.foundation.shape.RoundedCornerShape(99.dp), color = Color(0xB3000000)) {
            TextButton(onClick = { auto = 0 }) { Text("⏸ Autoscroll", color = Color.White) }
        }
        // franja del borde izquierdo: arrastrar arriba/abajo cambia el brillo (los toques normales pasan a la página)
        Box(Modifier.align(Alignment.CenterStart).fillMaxHeight(0.7f).width(26.dp).pointerInput(Unit) {
            detectVerticalDragGestures { change, dy ->
                change.consume(); brightShown = true
                setBright((if (bright <= 0f) 0.5f else bright) - dy / size.height * 1.2f)
            }
        })
        if (brightShown) Surface(Modifier.align(Alignment.Center), shape = androidx.compose.foundation.shape.RoundedCornerShape(16.dp), color = Color(0xCC000000)) {
            Text("☀ ${(if (bright <= 0f) 50 else (bright * 100).toInt())}%", Modifier.padding(horizontal = 18.dp, vertical = 10.dp), color = Color.White, style = MaterialTheme.typography.titleMedium)
        }
    }
}
private var pending by mutableStateOf<Int?>(null)

@Composable
private fun AnimatedUi(visible: Boolean, align: Alignment, content: @Composable () -> Unit) = Box(Modifier.fillMaxSize(), align) {
    androidx.compose.animation.AnimatedVisibility(visible, enter = androidx.compose.animation.fadeIn(), exit = androidx.compose.animation.fadeOut()) { content() }
}

@Composable
private fun SliderBar(visible: Boolean, page: Int, n: Int, rtl: Boolean, jump: (Int) -> Unit) = AnimatedUi(visible, Alignment.BottomCenter) {
    Column(Modifier.fillMaxWidth().background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xD9000000)))).navigationBarsPadding().padding(horizontal = 20.dp, vertical = 12.dp)) {
        Text("${page + 1} / $n", color = Color.White, modifier = Modifier.align(Alignment.CenterHorizontally), style = MaterialTheme.typography.labelLarge)
        if (n > 1) Slider(value = page.toFloat(), onValueChange = { jump(it.toInt()) }, valueRange = 0f..(n - 1).toFloat(), modifier = Modifier.then(if (rtl) Modifier.graphicsLayerFlip() else Modifier))
    }
}
private fun Modifier.graphicsLayerFlip() = this.then(Modifier.graphicsLayer { scaleX = -1f })

@Composable
private fun PageImage(model: Any, scale: ContentScale, modifier: Modifier, webtoon: Boolean = false) {
    SubcomposeAsyncImage(model, null, modifier, contentScale = scale,
        loading = { Box(if (webtoon) Modifier.fillMaxWidth().height(420.dp) else Modifier.fillMaxSize(), Alignment.Center) { CircularProgressIndicator(color = Violet) } },
        error = { Box(Modifier.fillMaxWidth().height(200.dp), Alignment.Center) { Text("No se pudo cargar la página", color = Color.Gray) } })
}

@Composable
private fun EndCard(ci: ChapterInfo, nav: NavHostController) = Column(Modifier.fillMaxWidth().padding(32.dp), horizontalAlignment = Alignment.CenterHorizontally) {
    Text("Fin del capítulo ${fmtNum(ci.chapter.number)}", color = Color.White, style = MaterialTheme.typography.titleMedium)
    Spacer(Modifier.height(16.dp))
    if (ci.next > 0) Button(onClick = { nav.navigate("reader/${ci.next}") { popUpTo("reader/${ci.chapter.id}") { inclusive = true } } }, shape = androidx.compose.foundation.shape.RoundedCornerShape(16.dp)) { Text("Siguiente capítulo"); Spacer(Modifier.width(6.dp)); Icon(Icons.Default.ArrowForward, null) }
    else Text("Estás al día 🎉", color = Color.White)
    TextButton(onClick = { nav.popBackStack() }) { Text("Volver al manga") }
}

/** Página con zoom: pellizco, doble toque (1× ↔ 2,5×) y arrastre cuando está ampliada. Con 1× no consume gestos, así el pager sigue deslizando. */
@Composable
private fun ZoomPage(onZoom: (Boolean) -> Unit, onTap: (Float) -> Unit, content: @Composable () -> Unit) {
    var scale by remember { mutableFloatStateOf(1f) }
    var off by remember { mutableStateOf(Offset.Zero) }
    var size by remember { mutableStateOf(IntSize.Zero) }
    fun clamp(o: Offset, sc: Float): Offset { val mx = size.width * (sc - 1) / 2; val my = size.height * (sc - 1) / 2; return Offset(o.x.coerceIn(-mx, mx), o.y.coerceIn(-my, my)) }
    Box(Modifier.fillMaxSize().onSizeChanged { size = it }
        .pointerInput(Unit) { detectTapGestures(onDoubleTap = { p ->
            if (scale > 1f) { scale = 1f; off = Offset.Zero } else { scale = 2.5f; off = clamp(Offset((size.width / 2 - p.x) * 1.5f, (size.height / 2 - p.y) * 1.5f), 2.5f) }
            onZoom(scale > 1f)
        }, onTap = { p -> onTap(p.x / size.width.coerceAtLeast(1)) }) }
        .pointerInput(Unit) {
            awaitEachGesture {
                awaitFirstDown(requireUnconsumed = false)
                do {
                    val ev = awaitPointerEvent()
                    if (ev.changes.size > 1 || scale > 1f) {
                        val z = ev.calculateZoom(); val pan = ev.calculatePan()
                        scale = (scale * z).coerceIn(1f, 5f)
                        off = if (scale <= 1f) Offset.Zero else clamp(off + pan, scale)
                        onZoom(scale > 1f)
                        ev.changes.forEach { if (it.positionChanged()) it.consume() }
                    }
                } while (ev.changes.any { it.pressed })
            }
        }
        .graphicsLayer { scaleX = scale; scaleY = scale; translationX = off.x; translationY = off.y }) { content() }
}

@Composable
fun BrightnessEffect(level: Float) {
    val ctx = LocalContext.current
    DisposableEffect(level) {
        val w = (ctx as Activity).window
        w.attributes = w.attributes.apply { screenBrightness = if (level <= 0f) android.view.WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE else level }
        onDispose { w.attributes = w.attributes.apply { screenBrightness = android.view.WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE } }
    }
}
