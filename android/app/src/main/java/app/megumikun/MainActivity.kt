package app.megumikun

import android.Manifest
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.*
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.*
import androidx.navigation.navArgument
import app.megumikun.data.ApiError
import app.megumikun.data.Release
import app.megumikun.data.Updater
import app.megumikun.ui.*
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private var openManga by mutableLongStateOf(0L)
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        openManga = intent.getLongExtra("manga", 0L)
        app.megumikun.ui.ThemePref.load(this)
        setContent { MegumiTheme { Root(openManga) { openManga = 0 } } }
    }
    override fun onNewIntent(intent: android.content.Intent) { super.onNewIntent(intent); openManga = intent.getLongExtra("manga", 0L) }
}

private enum class Gate { Checking, Server, Login, Email, Ready }
private data class Tab(val route: String, val label: String, val icon: ImageVector, val iconOn: ImageVector)
private val tabs = listOf(
    Tab("home", "Inicio", Icons.Outlined.Home, Icons.Filled.Home),
    Tab("library", "Biblioteca", Icons.Outlined.CollectionsBookmark, Icons.Filled.CollectionsBookmark),
    Tab("explore", "Explorar", Icons.Outlined.Explore, Icons.Filled.Explore),
    Tab("downloads", "Descargas", Icons.Outlined.DownloadForOffline, Icons.Filled.DownloadForOffline),
    Tab("more", "Más", Icons.Outlined.Menu, Icons.Filled.Menu),
)

@Composable
private fun Root(openManga: Long, consumed: () -> Unit) {
    val net = App.inst.net
    var gate by remember { mutableStateOf(Gate.Checking) }
    var offlineMode by remember { mutableStateOf(false) }
    var emailUser by remember { mutableStateOf("") }
    var emailCur by remember { mutableStateOf("") }
    val scope = rememberCoroutineScope()
    LaunchedEffect(gate) {
        if (gate == Gate.Checking) {
            gate = if (net.base.isEmpty()) Gate.Server else try { val me = net.me(); if (me == null) Gate.Login else if (me.emailRequired) { emailUser = me.user?.username ?: ""; emailCur = me.user?.email ?: ""; Gate.Email } else Gate.Ready }
            catch (e: ApiError) { offlineMode = true; Gate.Ready } // servidor inalcanzable: se entra para leer lo descargado en el teléfono
        }
    }
    val askNotif = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    LaunchedEffect(gate) { if (gate == Gate.Ready && android.os.Build.VERSION.SDK_INT >= 33) askNotif.launch(Manifest.permission.POST_NOTIFICATIONS) }

    when (gate) {
        Gate.Checking -> Centered { CircularProgressIndicator() }
        Gate.Server -> ServerScreen { gate = Gate.Checking }
        Gate.Login -> LoginScreen(onChangeServer = { gate = Gate.Server }) { gate = Gate.Checking }
        Gate.Email -> EmailGateScreen(emailUser, emailCur, onRecheck = { gate = Gate.Checking }, onLogout = { scope.launch { net.logout(); gate = Gate.Login } })
        Gate.Ready -> {
            LaunchedEffect(Unit) { App.inst.sendPendingCrash() }
            val gsp = remember { App.inst.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE) }
            var showGuide by remember { mutableStateOf(!gsp.getBoolean("guideSeen", false)) }
            if (showGuide) app.megumikun.ui.GuideDialog { showGuide = false; gsp.edit().putBoolean("guideSeen", true).apply() }
            Shell(openManga, consumed, offlineMode, onLogout = { scope.launch { net.logout(); gate = Gate.Login } }, onChangeServer = { scope.launch { net.logout(); gate = Gate.Server } }, onRetry = { offlineMode = false; gate = Gate.Checking }) }
    }
}

@Composable
private fun Shell(openManga: Long, consumed: () -> Unit, offlineMode: Boolean, onLogout: () -> Unit, onChangeServer: () -> Unit, onRetry: () -> Unit) {
    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val route = entry?.destination?.route
    val ctx = androidx.compose.ui.platform.LocalContext.current
    var release by remember { mutableStateOf<Release?>(null) }
    var progress by remember { mutableStateOf<Float?>(null) }
    var updErr by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    // cada vez que la app vuelve al primer plano: pregunta al servidor si hay versión nueva
    androidx.lifecycle.compose.LifecycleResumeEffect(Unit) {
        if (!offlineMode) scope.launch { release = Updater.check(App.inst.net, ctx) }
        onPauseOrDispose {}
    }
    release?.let { r ->
        AlertDialog(onDismissRequest = { if (progress == null) release = null },
            title = { Text("Actualización disponible") },
            text = { Column { Text("Yomikaze ${r.versionName} está publicada en tu servidor (tienes la ${Updater.installedName(ctx)}).")
                if (r.notes.isNotBlank()) Text(r.notes, Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodySmall)
                progress?.let { LinearProgressIndicator(progress = { it }, Modifier.fillMaxWidth().padding(top = 12.dp)) }
                updErr?.let { Text(it, Modifier.padding(top = 8.dp), color = MaterialTheme.colorScheme.error) } } },
            confirmButton = { TextButton(enabled = progress == null, onClick = { progress = 0f; updErr = null; scope.launch { updErr = Updater.downloadAndInstall(App.inst.net, ctx, r) { progress = it }; progress = null; if (updErr == null) release = null } }) { Text("Actualizar") } },
            dismissButton = { TextButton(enabled = progress == null, onClick = { release = null }) { Text("Más tarde") } })
    }
    LaunchedEffect(openManga) { if (openManga > 0) { nav.navigate("manga/$openManga"); consumed() } }
    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        bottomBar = {
            AnimatedVisibility(route in tabs.map { it.route }, enter = slideInVertically { it }, exit = slideOutVertically { it }) {
                NavigationBar(containerColor = MaterialTheme.colorScheme.surfaceContainer) {
                    tabs.forEach { t ->
                        val on = route == t.route
                        NavigationBarItem(selected = on, onClick = { nav.go(t.route) }, icon = { Icon(if (on) t.iconOn else t.icon, null) }, label = { Text(t.label) })
                    }
                }
            }
        },
    ) { pad ->
        Column(Modifier.padding(bottom = pad.calculateBottomPadding()).fillMaxSize()) {
            if (offlineMode) Surface(color = MaterialTheme.colorScheme.errorContainer) {
                Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 16.dp, vertical = 6.dp), verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    Text("Sin conexión: solo lo descargado en el teléfono", Modifier.weight(1f), style = MaterialTheme.typography.labelMedium)
                    TextButton(onClick = onRetry) { Text("Reintentar") }
                }
            }
            NavHost(nav, startDestination = if (offlineMode) "downloads" else "home", modifier = Modifier.weight(1f)) {
                composable("home") { HomeScreen(nav) }
                composable("library") { LibraryScreen(nav) }
                composable("explore") { ExploreScreen(nav) }
                composable("downloads") { DownloadsScreen(nav) }
                composable("more") { MoreScreen(nav, onLogout) }
                composable("achievements") { AchievementsScreen(nav) }
                composable("updates") { UpdatesScreen(nav) }
                composable("sources") { SourcesScreen(nav) }
                composable("settings") { SettingsScreen(nav, onLogout, onChangeServer) }
                composable("manga/{id}", listOf(navArgument("id") { type = NavType.LongType })) { MangaScreen(nav, it.arguments!!.getLong("id")) }
                composable("reader/{id}", listOf(navArgument("id") { type = NavType.LongType })) { ReaderScreen(nav, it.arguments!!.getLong("id")) }
            }
        }
    }
}

fun NavHostController.go(route: String) = navigate(route) {
    popUpTo(graph.startDestinationId) { saveState = true }; launchSingleTop = true; restoreState = true
}
