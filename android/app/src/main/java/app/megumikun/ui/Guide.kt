package app.megumikun.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.background
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private val STEPS = listOf(
    Triple("👋", "¡Bienvenido a Yomikaze!", "Tu biblioteca de manga, manhwa y manhua en el bolsillo. Esta guía rápida te enseña lo esencial."),
    Triple("🔎", "Explora y encuentra", "En Explorar elige «Servidor» (lo ya descargado, primero), «Todos» o una fuente. La búsqueda perdona tildes y errores. Filtra por género, estado y zona."),
    Triple("⭐", "Arma tu biblioteca", "Abre una obra y pulsa «Añadir a biblioteca». Organízala en estantes y colecciones. Recibirás avisos de capítulos nuevos."),
    Triple("📖", "Lee a tu manera", "Vertical continuo (el siguiente capítulo se carga solo) o página a página. Toca el centro para los controles, pellizca para zoom y desliza por el borde izquierdo para el brillo. Cada obra recuerda su modo."),
    Triple("⬇️", "Descarga y lee sin conexión", "Mantén pulsado un capítulo para seleccionar varios y descargarlos al teléfono. Las descargas inteligentes preparan los próximos y borran los leídos."),
    Triple("🔒", "Tu espacio", "Tu progreso y ajustes son solo tuyos y se sincronizan con la web. El contenido +18 está oculto hasta que lo actives. Puedes reabrir esta guía en Ajustes."),
)

/** Guía de bienvenida de varios pasos; [onClose] se llama al terminar o saltar. */
@Composable
fun GuideDialog(onClose: () -> Unit) {
    var i by remember { mutableIntStateOf(0) }
    val (icon, title, text) = STEPS[i]
    AlertDialog(onDismissRequest = onClose, shape = androidx.compose.foundation.shape.RoundedCornerShape(28.dp),
        title = null,
        text = {
            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                Text(icon, fontSize = 52.sp)
                Spacer(Modifier.height(8.dp))
                Text(title, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
                Spacer(Modifier.height(8.dp))
                Text(text, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Spacer(Modifier.height(16.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    STEPS.indices.forEach { k -> Box(Modifier.size(8.dp).background(if (k == i) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant, CircleShape)) }
                }
            }
        },
        confirmButton = { Button(onClick = { if (i == STEPS.lastIndex) onClose() else i++ }) { Text(if (i == STEPS.lastIndex) "¡Empezar!" else "Siguiente") } },
        dismissButton = { Row { if (i > 0) TextButton(onClick = { i-- }) { Text("Atrás") }; TextButton(onClick = onClose) { Text("Saltar") } } })
}
