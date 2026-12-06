package app.megumikun.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.background
import androidx.compose.material3.*
import androidx.compose.runtime.*
import kotlinx.coroutines.launch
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

@Composable
fun SpamNote() {
    Surface(Modifier.fillMaxWidth(), shape = androidx.compose.foundation.shape.RoundedCornerShape(14.dp), color = androidx.compose.ui.graphics.Color(0x33FFB02E)) {
        Text("📬 ¿No te llega el correo? Búscalo en Spam / Correo no deseado (o Promociones) y márcalo como «No es spam». Puede tardar un par de minutos.", Modifier.padding(12.dp), style = MaterialTheme.typography.bodySmall)
    }
}

/** Pide ayuda por correo: llega a los administradores, que responden al correo indicado. */
@Composable
fun SupportDialog(username: String, onClose: () -> Unit) {
    var email by remember { mutableStateOf("") }; var msg by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }; var res by remember { mutableStateOf<String?>(null) }; var ok by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    AlertDialog(onDismissRequest = onClose, title = { Text("Ayuda y soporte") },
        text = { Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (ok) { Text("¡Listo! Recibimos tu mensaje y te responderemos a ${email.trim()}."); SpamNote() }
            else {
                Text("Cuéntanos qué pasa; un administrador te responderá por correo.", style = MaterialTheme.typography.bodyMedium)
                OutlinedTextField(email, { email = it }, singleLine = true, label = { Text("Tu correo") }, modifier = Modifier.fillMaxWidth(),
                    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Email))
                OutlinedTextField(msg, { msg = it }, label = { Text("Tu mensaje") }, minLines = 4, maxLines = 6, modifier = Modifier.fillMaxWidth())
                res?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
            }
        } },
        confirmButton = { if (ok) TextButton(onClick = onClose) { Text("Cerrar") } else TextButton(enabled = !busy && email.contains("@") && msg.trim().length >= 10, onClick = {
            busy = true; res = null
            scope.launch { try { app.megumikun.App.inst.net.support(email, msg, username); ok = true } catch (e: app.megumikun.data.ApiError) { res = e.message }; busy = false }
        }) { Text(if (busy) "Enviando…" else "Enviar") } },
        dismissButton = { if (!ok) TextButton(onClick = onClose) { Text("Cancelar") } })
}
