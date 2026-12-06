package app.megumikun.data

import android.content.Context
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.io.File

@Serializable data class OfflineChapter(val manga: MiniManga, val chapter: Chapter, val pages: Int, val bytes: Long = 0, val savedAt: Long = 0)

/** Capítulos guardados en el teléfono: carpeta con las páginas + un índice JSON. Se leen sin red. */
class Offline(ctx: Context) {
    private val root = File(ctx.filesDir, "offline").apply { mkdirs() }
    private val idx = File(root, "index.json")
    private val json = Json { ignoreUnknownKeys = true }
    private val _items = MutableStateFlow(load())
    val items: StateFlow<List<OfflineChapter>> = _items
    /** progreso en curso: chapterId -> 0..1 */
    val progress = MutableStateFlow<Map<Long, Float>>(emptyMap())

    private fun load(): List<OfflineChapter> = runCatching { json.decodeFromString<List<OfflineChapter>>(idx.readText()) }.getOrDefault(emptyList())
    @Synchronized private fun save(l: List<OfflineChapter>) { idx.writeText(json.encodeToString(l)); _items.value = l }

    fun dir(chapterId: Long) = File(root, chapterId.toString())
    fun has(chapterId: Long) = _items.value.any { it.chapter.id == chapterId }
    fun pageFiles(chapterId: Long): List<File> = dir(chapterId).listFiles()?.filter { it.name.startsWith("p") }?.sortedBy { it.name } ?: emptyList()
    fun coverFile(mangaId: Long) = File(root, "cover_$mangaId.jpg")

    @Synchronized fun add(e: OfflineChapter) = save(_items.value.filter { it.chapter.id != e.chapter.id } + e)
    @Synchronized fun remove(chapterId: Long) { dir(chapterId).deleteRecursively(); save(_items.value.filter { it.chapter.id != chapterId }) }
    fun totalBytes() = _items.value.sumOf { it.bytes }
}
