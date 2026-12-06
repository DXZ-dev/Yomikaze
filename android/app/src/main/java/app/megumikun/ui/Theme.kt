package app.megumikun.ui

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

val Violet = Color(0xFFB69CFF)
val Pink = Color(0xFFFF7AB6)
val Ink = Color(0xFF0B0B12)

private val dark = darkColorScheme(
    primary = Violet, onPrimary = Color(0xFF1E0F4A), primaryContainer = Color(0xFF3A2A7A), onPrimaryContainer = Color(0xFFE6DEFF),
    secondary = Pink, onSecondary = Color(0xFF4A0A2A), tertiary = Color(0xFF7AE0D0),
    background = Ink, onBackground = Color(0xFFE9E7F2), surface = Color(0xFF12121C), onSurface = Color(0xFFE9E7F2),
    surfaceVariant = Color(0xFF1B1B29), onSurfaceVariant = Color(0xFFB0AEC0), surfaceContainer = Color(0xFF161622),
    surfaceContainerHigh = Color(0xFF1D1D2C), surfaceContainerHighest = Color(0xFF252538), outline = Color(0xFF3A3A50), error = Color(0xFFFF8A8A),
)
private val light = lightColorScheme(primary = Color(0xFF5B3FD6), secondary = Color(0xFFD6307A), background = Color(0xFFFAF8FF), surface = Color(0xFFFFFFFF))

private val type = Typography().run {
    copy(headlineMedium = headlineMedium.copy(fontWeight = FontWeight.ExtraBold, letterSpacing = (-0.5).sp),
        titleLarge = titleLarge.copy(fontWeight = FontWeight.Bold), titleMedium = titleMedium.copy(fontWeight = FontWeight.SemiBold),
        labelLarge = TextStyle(fontWeight = FontWeight.SemiBold, fontSize = 14.sp))
}

/** Tema elegido en Ajustes: "dark" (por defecto), "light" o "system". Se aplica al instante. */
object ThemePref {
    var mode by mutableStateOf("dark")
    fun load(ctx: android.content.Context) { mode = ctx.getSharedPreferences("settings", android.content.Context.MODE_PRIVATE).getString("theme", "dark")!! }
}

@Composable
fun MegumiTheme(dynamic: Boolean = false, content: @Composable () -> Unit) {
    val ctx = LocalContext.current
    val d = when (ThemePref.mode) { "light" -> false; "system" -> isSystemInDarkTheme(); else -> true } // por defecto oscuro (comodidad y ahorro en OLED)
    val scheme = when {
        dynamic && Build.VERSION.SDK_INT >= 31 -> if (d) dynamicDarkColorScheme(ctx) else dynamicLightColorScheme(ctx)
        d -> dark
        else -> light
    }
    MaterialTheme(colorScheme = scheme, typography = type, content = content)
}
