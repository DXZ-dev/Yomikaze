package app.megumikun.data

import kotlinx.serialization.Serializable

@Serializable data class Resume(val chapterId: Long = 0, val number: Double = 0.0, val title: String = "", val page: Int = 0, val started: Boolean = false)

@Serializable data class Manga(
    val id: Long, val source: String = "", val sourceName: String = "", val cover: String = "", val title: String = "",
    val description: String = "", val author: String = "", val artist: String = "", val status: String = "",
    val genres: List<String> = emptyList(), val adult: Boolean = false, val zone: String = "", val inLibrary: Boolean = false,
    val unread: Int = 0, val downloaded: Int = 0, val shelf: String = "", val total: Int = 0, val readCount: Int = 0,
    val lastReadAt: Long = 0, val resume: Resume? = null,
)

@Serializable data class Chapter(
    val id: Long, val mangaId: Long = 0, val title: String = "", val number: Double = 0.0, val volume: String = "",
    val lang: String = "", val scanlator: String = "", val publishedAt: Long = 0, val pageCount: Int = 0,
    val page: Int = 0, val read: Boolean = false, val download: String = "",
)

@Serializable data class SourceInfo(val id: String, val name: String, val lang: String = "", val kind: String = "", val adult: Boolean = false, val latest: Boolean = false, val health: String = "unknown")
@Serializable data class SourcesResp(val sources: List<SourceInfo> = emptyList())
@Serializable data class ListResp(val items: List<Manga> = emptyList(), val hasNext: Boolean = false, val failed: List<String> = emptyList())
@Serializable data class MangaResp(val manga: Manga, val warning: String? = null)
@Serializable data class ChaptersResp(val chapters: List<Chapter> = emptyList(), val stale: Boolean = false)
@Serializable data class DownloadedManga(val manga: Manga, val chapters: List<Chapter> = emptyList())
@Serializable data class DownloadsResp(val items: List<DownloadedManga> = emptyList(), val bytes: Long = 0)
@Serializable data class MiniManga(val id: Long = 0, val title: String = "", val cover: String = "", val adult: Boolean = false, val source: String = "", val sourceName: String = "")
@Serializable data class ChapterInfo(val chapter: Chapter, val manga: MiniManga = MiniManga(), val prev: Long = 0, val next: Long = 0, val count: Int = 0, val error: String? = null, val detail: String? = null, val fallback: Boolean = false)
@Serializable data class User(val id: Long = 0, val username: String = "", val role: String = "user", val email: String = "", val verified: Boolean = false)
@Serializable data class Prefs(val adultEnabled: Boolean = false)
@Serializable data class MeResp(val user: User? = null, val version: String = "", val emailRequired: Boolean = false)
/** Racha de días seguidos que la persona ha entrado. */
@Serializable data class VisitResp(val streak: Int = 0, val best: Int = 0, val last: String = "", val new: Boolean = false)
/** Nivel y XP (hasta el nivel 1000): 10 XP por capítulo leído y 100 por serie completa. */
@Serializable data class XpResp(val level: Int = 1, val max: Boolean = false, val xp: Int = 0, val need: Int = 80, val total: Int = 0, val pct: Int = 0, val title: String = "Novato", val icon: String = "🌱", val nextTitle: String = "", val nextTitleAt: Int = 0, val chapters: Int = 0, val series: Int = 0, val chapterXp: Int = 0, val seriesXp: Int = 0)
@Serializable data class Notif(
    val id: Long, val mangaId: Long = 0, val chapterId: Long = 0, val title: String = "", val cover: String = "", val sourceName: String = "",
    val adult: Boolean = false, val count: Int = 1, val firstNumber: Double = 0.0, val lastNumber: Double = 0.0, val state: String = "new",
    val createdAt: Long = 0, val updatedAt: Long = 0, val downloaded: Boolean = false,
)
@Serializable data class NotifCounts(val new: Int = 0, val read: Int = 0, val archived: Int = 0)
@Serializable data class NotifResp(val items: List<Notif> = emptyList(), val hasMore: Boolean = false, val counts: NotifCounts = NotifCounts())
@Serializable data class CountResp(val counts: NotifCounts = NotifCounts())
@Serializable data class ServerCopy(val mangaId: Long = 0, val title: String = "", val sourceName: String = "", val chapters: Int = 0)
@Serializable data class CopiesResp(val copies: List<ServerCopy> = emptyList())
@Serializable data class Collection(val id: Long, val name: String, val count: Int = 0, val mangaIds: List<Long> = emptyList())
@Serializable data class CollectionsResp(val collections: List<Collection> = emptyList())
@Serializable data class Stats(val chaptersRead: Int = 0, val seriesRead: Int = 0, val library: Int = 0, val week: Int = 0, val month: Int = 0, val streak: Int = 0, val bestStreak: Int = 0, val level: Int = 1, val xp: Int = 0, val nextXp: Int = 100, val badges: List<Badge> = emptyList())
@Serializable data class Badge(val id: String = "", val icon: String = "", val name: String = "", val desc: String = "", val have: Int = 0, val target: Int = 1, val done: Boolean = false)

@Serializable data class AdminSource(val id: String = "", val name: String = "", val status: String = "unknown", val ms: Long = 0)
@Serializable data class AdminInfo(val version: String = "", val sources: List<AdminSource> = emptyList(), val crashes: Int = 0, val lastBackupAt: Long = 0, val diskFree: Long = 0, val diskTotal: Long = 0, val downloadBytes: Long = 0)
@Serializable data class CrashItem(val name: String = "", val text: String = "")
@Serializable data class CrashList(val items: List<CrashItem> = emptyList())

@Serializable data class StatusResp(val emailVerification: Boolean = false, val needsSetup: Boolean = false)
