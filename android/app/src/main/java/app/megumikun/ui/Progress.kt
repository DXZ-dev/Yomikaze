package app.megumikun.ui

import androidx.compose.animation.core.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.megumikun.data.VisitResp
import app.megumikun.data.XpResp

private val MILESTONES = listOf(3, 7, 14, 30, 60, 100, 200, 365, 500, 1000)

/** Mensaje de bienvenida del día según la racha. */
fun streakMessage(v: VisitResp, name: String): String {
    val n = v.streak
    return when {
        n <= 1 -> "¡Hola${if (v.best > 1) " de nuevo" else ""}, $name! Empezamos una racha nueva 🌱"
        n in MILESTONES -> "¡$n días seguidos, $name! Esto ya es un hábito 🎉"
        else -> listOf("¡Qué bueno verte", "¡Bienvenido de vuelta", "¡Tu casa te esperaba", "¡Un día más juntos")[n % 4] + ", $name! Llevas $n días seguidos 🔥"
    }
}

/** Llama animada con los días seguidos que has entrado; más rápida y brillante con rachas largas. */
@Composable
fun StreakChip(v: VisitResp) {
    var open by remember { mutableStateOf(false) }
    val inf = rememberInfiniteTransition(label = "flame")
    val ms = if (v.streak >= 30) 520 else if (v.streak >= 7) 700 else 950
    val s by inf.animateFloat(1f, 1.18f, infiniteRepeatable(tween(ms, easing = FastOutSlowInEasing), RepeatMode.Reverse), label = "scale")
    Surface(onClick = { open = true }, shape = RoundedCornerShape(20.dp), color = MaterialTheme.colorScheme.surfaceContainerHigh) {
        Row(Modifier.padding(horizontal = 10.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("🔥", Modifier.scale(s), fontSize = 16.sp)
            Spacer(Modifier.width(4.dp))
            Text("${v.streak}", fontWeight = FontWeight.Bold)
        }
    }
    if (open) {
        val next = MILESTONES.firstOrNull { it > v.streak } ?: (v.streak + 1)
        val prev = MILESTONES.lastOrNull { it <= v.streak } ?: 0
        AlertDialog(onDismissRequest = { open = false }, confirmButton = { TextButton(onClick = { open = false }) { Text("Cerrar") } },
            title = { Text("🔥 ${v.streak} ${if (v.streak == 1) "día" else "días"} seguidos") },
            text = { Column {
                LinearProgressIndicator(progress = { ((v.streak - prev).toFloat() / (next - prev)).coerceIn(0f, 1f) }, Modifier.fillMaxWidth())
                Text("Faltan ${next - v.streak} ${if (next - v.streak == 1) "día" else "días"} para los $next. Tu récord: ${v.best}.", Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodyMedium)
                Text("Cada día que entras suma. Esta es tu casa 🏠", Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodySmall)
            } })
    }
}

/** Nivel (1–1000) con anillo de progreso y el icono de tu rango. */
@Composable
fun XpChip(x: XpResp) {
    var open by remember { mutableStateOf(false) }
    val p by animateFloatAsState(x.pct / 100f, tween(700), label = "xp")
    Surface(onClick = { open = true }, shape = RoundedCornerShape(20.dp), color = MaterialTheme.colorScheme.surfaceContainerHigh) {
        Row(Modifier.padding(horizontal = 8.dp, vertical = 5.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(26.dp), Alignment.Center) {
                CircularProgressIndicator(progress = { p }, Modifier.fillMaxSize(), strokeWidth = 2.5.dp, trackColor = MaterialTheme.colorScheme.outlineVariant)
                Text(x.icon, fontSize = 12.sp)
            }
            Spacer(Modifier.width(6.dp))
            Text("Nv ${x.level}", fontWeight = FontWeight.Bold, fontSize = 13.sp)
        }
    }
    if (open) AlertDialog(onDismissRequest = { open = false }, confirmButton = { TextButton(onClick = { open = false }) { Text("Cerrar") } },
        title = { Text("${x.icon} ${x.title}") },
        text = { Column {
            Text("Nivel ${x.level} de 1000 · ${x.total} XP en total", style = MaterialTheme.typography.bodyMedium)
            LinearProgressIndicator(progress = { p }, Modifier.fillMaxWidth().padding(top = 10.dp))
            Text(if (x.max) "¡Nivel máximo alcanzado! 👑" else "${x.xp} / ${x.need} XP para el nivel ${x.level + 1}", Modifier.padding(top = 6.dp), style = MaterialTheme.typography.bodySmall)
            Text("Capítulos leídos: ${x.chapters} × 10 = +${x.chapterXp}", Modifier.padding(top = 10.dp))
            Text("Series completas: ${x.series} × 100 = +${x.seriesXp}", Modifier.padding(top = 2.dp))
            if (x.nextTitle.isNotEmpty()) Text("Próximo rango: ${x.nextTitle} en el nivel ${x.nextTitleAt}.", Modifier.padding(top = 10.dp), style = MaterialTheme.typography.bodySmall)
            Text("Lee capítulos (+10 XP) y termina series enteras (+100 XP) para subir de nivel.", Modifier.padding(top = 6.dp), style = MaterialTheme.typography.bodySmall)
        } })
}
