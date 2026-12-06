package app.megumikun

import app.megumikun.data.*
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test
import java.io.File

/** Decodifica con los modelos de la app respuestas REALES de Mangaku (app/src/test/resources/fx). Si el servidor cambia un tipo, esto falla antes de publicar. */
class ApiContractTest {
    private val json = Json { ignoreUnknownKeys = true; coerceInputValues = true; explicitNulls = false }
    private fun fx(n: String) = File("src/test/resources/fx/$n.json").readText()

    @Test fun me() { val r = json.decodeFromString<MeResp>(fx("me")); assertEquals("tester", r.user?.username) }
    @Test fun sources() { assertTrue(json.decodeFromString<SourcesResp>(fx("sources")).sources.isNotEmpty()) }
    @Test fun explore() { val r = json.decodeFromString<ListResp>(fx("src_popular")); assertTrue(r.items.isNotEmpty()); assertTrue(r.items.all { it.cover.startsWith("/api/") }) }
    @Test fun exploreAllWithFailures() { json.decodeFromString<ListResp>(fx("explore_all")) }
    @Test fun search() { assertTrue(json.decodeFromString<ListResp>(fx("search")).items.isNotEmpty()) }
    @Test fun manga() { assertTrue(json.decodeFromString<MangaResp>(fx("manga")).manga.title.isNotEmpty()) }
    @Test fun chapters() { assertTrue(json.decodeFromString<ChaptersResp>(fx("chapters")).chapters.isNotEmpty()) }
    @Test fun chapterInfoPrevNextAreIds() {
        val a = json.decodeFromString<ChapterInfo>(fx("chapter_info")); assertTrue(a.chapter.id > 0)
        val b = json.decodeFromString<ChapterInfo>(fx("chapter_info_edge")); assertTrue(b.prev >= 0 && b.next >= 0)
    }
    @Test fun library() { assertTrue(json.decodeFromString<ListResp>(fx("library")).items.any { it.inLibrary }) }
    @Test fun downloads() { json.decodeFromString<DownloadsResp>(fx("downloads")) }
    @Test fun notifications() { json.decodeFromString<NotifResp>(fx("notifs")); json.decodeFromString<CountResp>(fx("notif_count")) }
    @Test fun collections() { assertEquals(1, json.decodeFromString<CollectionsResp>(fx("collections")).collections.size) }
    @Test fun copies() { json.decodeFromString<CopiesResp>(fx("copies")) }
    @Test fun stats() { json.decodeFromString<Stats>(fx("stats")) }
    @Test fun sync() { json.decodeFromString<SyncResp>(fx("sync")); json.decodeFromString<Release>(fx("version")) }
}
