package app.megumikun.data

import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

class ApiError(message: String, val status: Int) : IOException(message) { val offline get() = status == 0 }

/** Cookies persistentes: la sesión del servidor sobrevive al cierre de la app. */
class PersistentCookies(ctx: Context) : CookieJar {
    private val sp = ctx.getSharedPreferences("cookies", Context.MODE_PRIVATE)
    private val mem = HashMap<String, Cookie>()
    init {
        sp.all.forEach { (k, v) -> (v as? String)?.let { s -> Cookie.parse(HttpUrl.Builder().scheme("http").host("localhost").build(), s)?.let { mem[k] = it } } }
    }
    @Synchronized override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
        val e = sp.edit()
        for (c in cookies) { mem[c.name] = c; if (c.persistent) e.putString(c.name, c.toString()) }
        e.apply()
    }
    @Synchronized override fun loadForRequest(url: HttpUrl): List<Cookie> = mem.values.filter { it.expiresAt > System.currentTimeMillis() }
    @Synchronized fun clear() { mem.clear(); sp.edit().clear().apply() }
}

class Net(private val ctx: Context) {
    companion object { const val DEFAULT_SERVER = "https://mg.servitechrd.us" }
    val json = Json { ignoreUnknownKeys = true; coerceInputValues = true; explicitNulls = false }
    val cookies = PersistentCookies(ctx)
    val client: OkHttpClient = OkHttpClient.Builder()
        .cookieJar(cookies)
        .connectTimeout(10, TimeUnit.SECONDS).readTimeout(60, TimeUnit.SECONDS)
        .addInterceptor { c -> c.proceed(c.request().newBuilder().header("X-Mangaku", "1").build()) }
        .build()
    private val sp = ctx.getSharedPreferences("settings", Context.MODE_PRIVATE)
    var base: String
        // servidor predeterminado desde la instalación; "Cambiar servidor" lo sustituye por el que elija el usuario
        get() = sp.getString("server", null)?.takeIf { it.isNotEmpty() } ?: DEFAULT_SERVER
        set(v) { sp.edit().putString("server", v.trim().trimEnd('/')).apply() }

    fun abs(path: String): String = if (path.startsWith("http")) path else base + path

    suspend inline fun <reified T> get(path: String): T = call("GET", path, null).let { json.decodeFromString<T>(it) }
    suspend fun send(method: String, path: String, body: JsonObject? = null): String = call(method, path, body)

    suspend fun call(method: String, path: String, body: JsonObject?): String = withContext(Dispatchers.IO) {
        if (base.isEmpty()) throw ApiError("Falta la dirección del servidor", 0)
        val rb = body?.let { it.toString().toRequestBody("application/json".toMediaType()) }
            ?: if (method == "GET" || method == "DELETE") null else "{}".toRequestBody("application/json".toMediaType())
        val req = Request.Builder().url(base + "/api" + path).method(method, rb).build()
        // las lecturas (GET) se reintentan 2 veces ante un corte momentáneo o un 502/503/504 de Cloudflare/servidor
        val tries = if (method == "GET") 3 else 1
        var last: ApiError? = null
        for (n in 1..tries) {
            try {
                return@withContext client.newCall(req).execute().use { r ->
                    val txt = r.body?.string().orEmpty()
                    if (!r.isSuccessful) {
                        val msg = runCatching { json.parseToJsonElement(txt).let { (it as JsonObject)["error"]?.toString()?.trim('"') } }.getOrNull()
                        throw ApiError(msg ?: "Error ${r.code}", r.code)
                    }
                    txt
                }
            } catch (e: ApiError) {
                if (e.status !in listOf(502, 503, 504)) throw e
                last = e
            } catch (e: IOException) { last = ApiError("Sin conexión con el servidor", 0) }
            if (n < tries) kotlinx.coroutines.delay(600L * n)
        }
        throw last!!
    }

    suspend fun login(user: String, pass: String): MeResp {
        val t = call("POST", "/login", buildJsonObject { put("username", user); put("password", pass) })
        return json.decodeFromString(t)
    }
    /** Prueba el servidor y fija la dirección FINAL (si http redirige a https, se guarda https para no romper el login). */
    suspend fun connect(raw: String): String = withContext(Dispatchers.IO) {
        var u = raw.trim().trimEnd('/'); if (!u.startsWith("http")) u = "http://$u"
        try {
            client.newCall(Request.Builder().url("$u/api/status").build()).execute().use { r ->
                if (!r.isSuccessful) throw ApiError("El servidor respondió ${r.code}", r.code)
                val f = r.request.url; base = "${f.scheme}://${f.host}" + if (f.port != HttpUrl.defaultPort(f.scheme)) ":${f.port}" else ""
                base
            }
        } catch (e: ApiError) { throw e } catch (e: IOException) { throw ApiError("No se pudo conectar: ${e.message}", 0) }
    }
    /** Preferencias del servidor (favSources, adultEnabled, idiomas…): las mismas que usa el panel web. */
    suspend fun prefs(): JsonObject = (json.parseToJsonElement(call("GET", "/me", null)) as JsonObject)["prefs"] as? JsonObject ?: JsonObject(emptyMap())
    suspend fun savePrefs(patch: Map<String, JsonElement>): JsonObject { val merged = JsonObject(prefs() + patch); call("PUT", "/prefs", merged); return merged }
    suspend fun register(user: String, pass: String, lang: String, email: String = "", captcha: Pair<String, String>? = null) {
        call("POST", "/register", buildJsonObject {
            put("username", user); put("password", pass); put("language", lang); if (email.isNotBlank()) put("email", email.trim())
            if (captcha != null) put("captcha", buildJsonObject { put("token", captcha.first); put("nonce", captcha.second) })
        })
    }
    /** «No soy un robot»: prueba de trabajo SHA-256 (16 bits de ceros) sobre un desafío del servidor; el servidor exige >2 s de antigüedad. */
    suspend fun solveCaptcha(): Pair<String, String> = withContext(Dispatchers.Default) {
        val c = json.parseToJsonElement(call("GET", "/captcha", null)) as JsonObject
        val token = (c["token"] as kotlinx.serialization.json.JsonPrimitive).content
        val bitsNeeded = (c["bits"] as? kotlinx.serialization.json.JsonPrimitive)?.content?.toIntOrNull() ?: 16
        kotlinx.coroutines.delay(2200)
        val md = java.security.MessageDigest.getInstance("SHA-256")
        var n = 0L
        while (true) {
            val d = md.digest("$token:$n".toByteArray())
            var z = 0
            for (b in d) { val v = b.toInt() and 0xff; if (v == 0) { z += 8; continue }; z += Integer.numberOfLeadingZeros(v) - 24; break }
            if (z >= bitsNeeded) return@withContext token to n.toString()
            n++
            if (n > 20_000_000L) throw ApiError("No se pudo verificar", 0)
        }
        @Suppress("UNREACHABLE_CODE") token to "0"
    }
    /** Pide el correo para restablecer la contraseña (respuesta siempre igual por seguridad). */
    suspend fun forgotPassword(identifier: String) {
        val cap = solveCaptcha()
        call("POST", "/password/forgot", buildJsonObject {
            put("identifier", identifier.trim()); put("website", "")
            put("captcha", buildJsonObject { put("token", cap.first); put("nonce", cap.second) })
        })
    }
    /** Envía una petición de ayuda por correo a los administradores. */
    suspend fun support(email: String, message: String, username: String) {
        val cap = solveCaptcha()
        call("POST", "/support", buildJsonObject {
            put("name", username); put("username", username); put("email", email.trim()); put("message", message.trim()); put("website", "")
            put("captcha", buildJsonObject { put("token", cap.first); put("nonce", cap.second) })
        })
    }
    suspend fun resendVerification(user: String, pass: String) { call("POST", "/register/resend", buildJsonObject { put("username", user); put("password", pass) }) }
    /** Cuenta el día de hoy (fecha local del teléfono) en la racha y devuelve la racha. */
    suspend fun visit(): VisitResp = json.decodeFromString(call("POST", "/me/visit", buildJsonObject { put("date", java.time.LocalDate.now().toString()) }))
    suspend fun xp(): XpResp = get("/me/xp")
    /** Añade o cambia el correo: se envía un enlace de verificación a la dirección nueva. */
    suspend fun changeEmail(email: String, password: String) { call("POST", "/me/email", buildJsonObject { put("email", email.trim()); put("password", password) }) }
    suspend fun resendMyEmail() { call("POST", "/me/email/resend", null) }
    suspend fun me(): MeResp? = try { get<MeResp>("/me") } catch (e: ApiError) { if (e.status == 401) null else throw e }
    suspend fun logout() { runCatching { call("POST", "/logout", null) }; cookies.clear(); app.megumikun.ui.ApiCache.clear() }
}
