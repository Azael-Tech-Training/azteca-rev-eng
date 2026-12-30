package com.azteca.envivotv.data

import com.azteca.envivotv.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.net.URLEncoder
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.TimeUnit

private data class DirectReleaseConfig(
    val graphqlUrl: String,
    val clientId: String,
    val liveIds: List<String>,
    val highlightEpisodeIds: List<String>,
    val categoryRefs: List<Pair<String, String>>
)

class AztecaRepository {
    private val client = OkHttpClient.Builder()
        .connectTimeout(12, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        .build()

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    @Volatile
    private var cachedRelease: DirectReleaseConfig? = null

    suspend fun loadHome(mode: DataSourceMode, bffBaseUrl: String): HomePayload = withContext(Dispatchers.IO) {
        val started = System.currentTimeMillis()
        when (mode) {
            DataSourceMode.GO_BFF -> loadHomeFromBff(bffBaseUrl.trimEnd('/'), started)
            DataSourceMode.DIRECT_MX -> loadHomeDirect(started)
        }
    }

    suspend fun resolveLiveStreamUrl(
        mode: DataSourceMode,
        bffBaseUrl: String,
        channel: LiveChannel
    ): String = withContext(Dispatchers.IO) {
        when (mode) {
            DataSourceMode.GO_BFF -> {
                val url = "${bffBaseUrl.trimEnd('/')}/api/v1/tv/live/${channel.id}/stream"
                val raw = getJson(url)
                val obj = JSONObject(raw)
                obj.optString("hlsUrl").ifBlank { channel.hlsUrl }
            }
            DataSourceMode.DIRECT_MX -> {
                val rc = getDirectRelease()
                val query = """query getLiveAccess(${'$'}id: String!) { getLive(_id: ${'$'}id) { _id accessToken } }"""
                val data = postGraphQL(rc, query, JSONObject().put("id", channel.id))
                val token = data.optJSONObject("getLive")?.optString("accessToken")?.trim().orEmpty()
                if (token.isNotEmpty()) {
                    "https://mdstrm.com/live-stream-playlist/${channel.id}.m3u8?access_token=${URLEncoder.encode(token, "UTF-8")}"
                } else {
                    "https://mdstrm.com/live-stream-playlist/${channel.id}.m3u8"
                }
            }
        }
    }

    suspend fun loadShowDetail(
        mode: DataSourceMode,
        bffBaseUrl: String,
        slug: String,
        seasonId: String = ""
    ): ShowDetailPayload = withContext(Dispatchers.IO) {
        when (mode) {
            DataSourceMode.GO_BFF -> loadShowFromBff(bffBaseUrl.trimEnd('/'), slug, seasonId)
            DataSourceMode.DIRECT_MX -> loadShowDirect(slug, seasonId)
        }
    }

    // -------------------------------------------------------------------------
    // Mode 1: Go BFF (/api/v1/tv/*)
    // -------------------------------------------------------------------------

    private fun loadHomeFromBff(baseUrl: String, started: Long): HomePayload {
        val raw = getJson("$baseUrl/api/v1/tv/home")
        val root = JSONObject(raw)

        val channels = parseBffChannels(root.optJSONArray("channels"))
        val highlights = parseBffEpisodes(root.optJSONArray("highlightEpisodes"))
        val rails = mutableListOf<VodRail>()
        val rawRails = root.optJSONArray("rails") ?: JSONArray()
        for (i in 0 until rawRails.length()) {
            val r = rawRails.getJSONObject(i)
            val shows = parseBffShows(r.optJSONArray("shows"))
            if (shows.isNotEmpty()) {
                rails += VodRail(
                    id = r.optString("id"),
                    name = r.optString("name"),
                    slug = r.optString("slug"),
                    shows = shows
                )
            }
        }

        return HomePayload(
            channels = channels,
            highlights = highlights,
            rails = rails,
            loadTimeMs = System.currentTimeMillis() - started,
            sourceLabel = "Go BFF · $baseUrl"
        )
    }

    private fun loadShowFromBff(baseUrl: String, slug: String, seasonId: String): ShowDetailPayload {
        val q = if (seasonId.isNotBlank()) "?season=${URLEncoder.encode(seasonId, "UTF-8")}" else ""
        val root = JSONObject(getJson("$baseUrl/api/v1/tv/shows/$slug$q"))
        val s = root.getJSONObject("show")
        val show = parseBffShow(s)

        val seasons = mutableListOf<ShowSeason>()
        val rawSeasons = root.optJSONArray("seasons") ?: JSONArray()
        for (i in 0 until rawSeasons.length()) {
            val se = rawSeasons.getJSONObject(i)
            seasons += ShowSeason(
                id = se.optString("id"),
                title = se.optString("title"),
                countEpisodes = se.optInt("countEpisodes")
            )
        }

        val episodes = parseBffEpisodes(root.optJSONArray("episodes"))
        return ShowDetailPayload(
            show = show,
            seasons = seasons,
            activeSeasonId = root.optString("activeSeasonId"),
            episodes = episodes
        )
    }

    private fun parseBffChannels(arr: JSONArray?): List<LiveChannel> {
        if (arr == null) return emptyList()
        val out = mutableListOf<LiveChannel>()
        for (i in 0 until arr.length()) {
            val c = arr.getJSONObject(i)
            val scheds = mutableListOf<ScheduleItem>()
            val rawSched = c.optJSONArray("schedules") ?: JSONArray()
            for (j in 0 until rawSched.length()) {
                val sc = rawSched.getJSONObject(j)
                scheds += ScheduleItem(
                    id = sc.optString("id"),
                    name = sc.optString("name").ifBlank { c.optString("name") },
                    description = sc.optString("description"),
                    startMs = parseIsoTime(sc.optString("dateStart")),
                    endMs = parseIsoTime(sc.optString("dateEnd")),
                    current = sc.optBoolean("current"),
                    dvr = sc.optBoolean("dvr")
                )
            }
            out += LiveChannel(
                id = c.optString("id"),
                name = c.optString("name"),
                logo = c.optString("logo"),
                hlsUrl = c.optString("hlsUrl"),
                schedules = scheds
            )
        }
        return out
    }

    private fun parseBffEpisodes(arr: JSONArray?): List<VodEpisode> {
        if (arr == null) return emptyList()
        val out = mutableListOf<VodEpisode>()
        for (i in 0 until arr.length()) {
            val e = arr.getJSONObject(i)
            out += VodEpisode(
                id = e.optString("id"),
                title = e.optString("title"),
                description = e.optString("description"),
                image = e.optString("image"),
                mediaId = e.optString("mediaId"),
                durationSec = e.optInt("durationSec"),
                hlsUrl = e.optString("hlsUrl"),
                showTitle = e.optString("showTitle")
            )
        }
        return out
    }

    private fun parseBffShows(arr: JSONArray?): List<VodShow> {
        if (arr == null) return emptyList()
        val out = mutableListOf<VodShow>()
        for (i in 0 until arr.length()) {
            out += parseBffShow(arr.getJSONObject(i))
        }
        return out
    }

    private fun parseBffShow(s: JSONObject): VodShow {
        val cats = mutableListOf<String>()
        val rawCats = s.optJSONArray("categories")
        if (rawCats != null) {
            for (i in 0 until rawCats.length()) cats += rawCats.optString(i)
        }
        return VodShow(
            id = s.optString("id"),
            slug = s.optString("slug"),
            title = s.optString("title"),
            description = s.optString("description"),
            landscapeImage = s.optString("landscapeImage"),
            coverImage = s.optString("coverImage"),
            seasonsCount = s.optInt("seasonsCount"),
            isVertical = s.optBoolean("isVertical"),
            yearRelease = s.optString("yearRelease"),
            rating = s.optString("rating"),
            categories = cats
        )
    }

    // -------------------------------------------------------------------------
    // Mode 2: Direct TV Azteca Mediastream GraphQL (TV's own Mexico IP)
    // -------------------------------------------------------------------------

    private fun getDirectRelease(): DirectReleaseConfig {
        cachedRelease?.let { return it }

        val boot = JSONObject(getJson(BuildConfig.OTT_BOOTSTRAP_URL))
        val releaseBase = boot.getString("data").trimEnd('/')
        val rel = JSONObject(getJson("$releaseBase/release.json"))

        val cfg = rel.getJSONObject("config")
        val api = cfg.getJSONObject("api")
        val gqlUrl = api.getString("nextUrl").trimEnd('/') + api.getString("graphPath")
        val clientId = api.getJSONObject("headers").getString("x-client-id")

        val liveIds = LinkedHashSet<String>()
        val highlightIds = mutableListOf<String>()
        val catRefs = mutableListOf<Pair<String, String>>()

        val homeLayouts = rel.optJSONObject("routes")
            ?.optJSONObject("Home")
            ?.optJSONArray("components") ?: JSONArray()

        for (i in 0 until homeLayouts.length()) {
            val comps = homeLayouts.getJSONObject(i).optJSONArray("components") ?: continue
            for (j in 0 until comps.length()) {
                val c = comps.getJSONObject(j)
                val name = c.optString("name")
                val props = c.optJSONObject("props") ?: continue
                when (name) {
                    "ComponentHeroEpg" -> {
                        val arr = props.optJSONArray("selectedLives") ?: continue
                        for (k in 0 until arr.length()) {
                            val id = arr.optString(k)
                            if (id.isNotBlank()) liveIds += id
                        }
                    }
                    "ComponentHighlightEpisodesVideoSlider" -> {
                        val arr = props.optJSONArray("episodes") ?: continue
                        for (k in 0 until arr.length()) {
                            val id = arr.optJSONObject(k)?.optString("id").orEmpty()
                            if (id.isNotBlank()) highlightIds += id
                        }
                    }
                    "ComponentSingleCategory" -> {
                        val catId = props.optString("categoryId")
                        val label = props.optJSONObject("managerLabelI18n")?.optString("es")
                            ?.takeIf { it.isNotBlank() }
                            ?: props.optString("managerLabel")
                        if (catId.isNotBlank()) catRefs += (catId to label)
                    }
                }
            }
        }

        val fallbackLives = cfg.optJSONObject("app")?.optJSONArray("epgLives") ?: JSONArray()
        for (i in 0 until fallbackLives.length()) {
            val id = fallbackLives.optJSONObject(i)?.optString("_id").orEmpty()
            if (id.isNotBlank()) liveIds += id
        }

        return DirectReleaseConfig(
            graphqlUrl = gqlUrl,
            clientId = clientId,
            liveIds = liveIds.toList(),
            highlightEpisodeIds = highlightIds,
            categoryRefs = catRefs.take(6)
        ).also { cachedRelease = it }
    }

    private suspend fun loadHomeDirect(started: Long): HomePayload = coroutineScope {
        val rc = getDirectRelease()

        val channelsDef = async { fetchDirectLiveEPG(rc) }
        val highlightsDef = async {
            if (rc.highlightEpisodeIds.isEmpty()) emptyList()
            else fetchDirectHighlightEpisodes(rc)
        }
        val railsDef = rc.categoryRefs.map { (catId, label) ->
            async { runCatching { fetchDirectCategory(rc, catId, label) }.getOrNull() }
        }

        val channels = channelsDef.await()
        val highlights = runCatching { highlightsDef.await() }.getOrDefault(emptyList())
        val rails = railsDef.awaitAll().filterNotNull().filter { it.shows.isNotEmpty() }

        HomePayload(
            channels = channels,
            highlights = highlights,
            rails = rails,
            loadTimeMs = System.currentTimeMillis() - started,
            sourceLabel = "Directo TV Azteca (IP local del TV)"
        )
    }

    private fun fetchDirectLiveEPG(rc: DirectReleaseConfig): List<LiveChannel> {
        val query = """
            query getLivesEpg(${'$'}page: Int = 1, ${'$'}hours: Int, ${'$'}ids: [String]) {
              getLives(ids: ${'$'}ids) {
                _id logo name
                schedules(hours: ${'$'}hours, page: {limit: 0, page: ${'$'}page}) {
                  _id name date_start date_end description current
                  show { title description }
                  live { dvr }
                }
              }
            }
        """.trimIndent()

        val vars = JSONObject()
            .put("page", 1)
            .put("hours", 24)
            .put("ids", JSONArray(rc.liveIds))

        val data = postGraphQL(rc, query, vars)
        val lives = data.optJSONArray("getLives") ?: JSONArray()
        val byId = HashMap<String, LiveChannel>()

        for (i in 0 until lives.length()) {
            val raw = lives.getJSONObject(i)
            val id = raw.optString("_id")
            val name = raw.optString("name").trim()
            val scheds = mutableListOf<ScheduleItem>()
            val rawSched = raw.optJSONArray("schedules") ?: JSONArray()
            for (j in 0 until rawSched.length()) {
                val s = rawSched.getJSONObject(j)
                val desc = s.optString("description").trim()
                    .ifBlank { s.optJSONObject("show")?.optString("description")?.trim().orEmpty() }
                scheds += ScheduleItem(
                    id = s.optString("_id"),
                    name = s.optString("name").trim().ifBlank { name },
                    description = desc,
                    startMs = parseIsoTime(s.optString("date_start")),
                    endMs = parseIsoTime(s.optString("date_end")),
                    current = s.optBoolean("current"),
                    dvr = s.optJSONObject("live")?.optBoolean("dvr") ?: false
                )
            }
            byId[id] = LiveChannel(
                id = id,
                name = name,
                logo = raw.optString("logo"),
                hlsUrl = "https://mdstrm.com/live-stream-playlist/$id.m3u8",
                schedules = scheds
            )
        }

        val ordered = mutableListOf<LiveChannel>()
        val seen = HashSet<String>()
        for (id in rc.liveIds) {
            byId[id]?.let {
                ordered += it
                seen += id
            }
        }
        for ((id, ch) in byId) {
            if (seen.add(id)) ordered += ch
        }
        return ordered
    }

    private fun fetchDirectHighlightEpisodes(rc: DirectReleaseConfig): List<VodEpisode> {
        val query = """
            query getHighlightEpisodes(${'$'}ids: [String]!) {
              getEpisodes(ids: ${'$'}ids) {
                _id title description images
                content { ... on Media { _id duration } }
                show { title }
              }
            }
        """.trimIndent()

        val data = postGraphQL(rc, query, JSONObject().put("ids", JSONArray(rc.highlightEpisodeIds)))
        return parseDirectEpisodes(data.optJSONArray("getEpisodes"))
    }

    private fun fetchDirectCategory(rc: DirectReleaseConfig, catId: String, labelOverride: String): VodRail? {
        val query = """
            query getCategoryWithContent(${'$'}id: String!, ${'$'}limit: Int = 10) {
              getCategory(_id: ${'$'}id) {
                _id name slug
                content(page: {limit: ${'$'}limit}) {
                  data {
                    ... on Show {
                      _id title description slug isVertical
                      details {
                        rating yearRelease shortDescription
                        images { cover landscape background }
                      }
                      totals { seasons }
                    }
                  }
                }
              }
            }
        """.trimIndent()

        val data = postGraphQL(rc, query, JSONObject().put("id", catId).put("limit", 10))
        val cat = data.optJSONObject("getCategory") ?: return null
        val arr = cat.optJSONObject("content")?.optJSONArray("data") ?: JSONArray()
        val shows = mutableListOf<VodShow>()
        for (i in 0 until arr.length()) {
            val s = arr.getJSONObject(i)
            val id = s.optString("_id")
            val title = s.optString("title").trim()
            if (id.isBlank() || title.isBlank()) continue
            val details = s.optJSONObject("details")
            val imgs = details?.optJSONObject("images")
            val bg = firstNonBlank(imgs?.optString("landscape"), imgs?.optString("background"), imgs?.optString("cover"))
            val cov = firstNonBlank(imgs?.optString("cover"), imgs?.optString("background"), imgs?.optString("landscape"))
            shows += VodShow(
                id = id,
                slug = s.optString("slug"),
                title = title,
                description = s.optString("description").trim(),
                landscapeImage = cropImage(bg, 480, 270),
                coverImage = cropImage(cov, 360, 480),
                seasonsCount = s.optJSONObject("totals")?.optInt("seasons") ?: 0,
                isVertical = s.optBoolean("isVertical"),
                yearRelease = details?.opt("yearRelease")?.toString()?.takeUnless { it == "null" }.orEmpty(),
                rating = details?.opt("rating")?.toString()?.takeUnless { it == "null" }.orEmpty()
            )
        }
        return VodRail(
            id = cat.optString("_id"),
            name = labelOverride.ifBlank { cat.optString("name").trim() },
            slug = cat.optString("slug"),
            shows = shows
        )
    }

    private fun loadShowDirect(slug: String, requestedSeasonId: String): ShowDetailPayload {
        val rc = getDirectRelease()
        val showQuery = """
            query getShowInfo(${'$'}id: String!) {
              getShow(_id: ${'$'}id) {
                _id title description slug isVertical
                categories { name }
                details { shortDescription longSynopsis rating yearRelease images { background cover landscape } }
              }
            }
        """.trimIndent()
        val s = postGraphQL(rc, showQuery, JSONObject().put("id", slug)).getJSONObject("getShow")
        val showId = s.getString("_id")
        val details = s.optJSONObject("details")
        val imgs = details?.optJSONObject("images")
        val cats = mutableListOf<String>()
        val rawCats = s.optJSONArray("categories") ?: JSONArray()
        for (i in 0 until rawCats.length()) cats += rawCats.getJSONObject(i).optString("name")

        val show = VodShow(
            id = showId,
            slug = s.optString("slug"),
            title = s.optString("title").trim(),
            description = s.optString("description").trim()
                .ifBlank { details?.optString("longSynopsis")?.trim().orEmpty() },
            landscapeImage = cropImage(
                firstNonBlank(imgs?.optString("landscape"), imgs?.optString("background"), imgs?.optString("cover")),
                960, 540
            ),
            coverImage = cropImage(
                firstNonBlank(imgs?.optString("cover"), imgs?.optString("background")),
                360, 480
            ),
            seasonsCount = 0,
            isVertical = s.optBoolean("isVertical"),
            yearRelease = details?.opt("yearRelease")?.toString()?.takeUnless { it == "null" }.orEmpty(),
            rating = details?.opt("rating")?.toString()?.takeUnless { it == "null" }.orEmpty(),
            categories = cats
        )

        val seasonsQuery = """query getSeasons(${'$'}id: String!) { getSeasons(show: ${'$'}id) { _id title count_episodes } }"""
        val rawSeasons = postGraphQL(rc, seasonsQuery, JSONObject().put("id", showId))
            .optJSONArray("getSeasons") ?: JSONArray()
        val seasons = mutableListOf<ShowSeason>()
        for (i in 0 until rawSeasons.length()) {
            val se = rawSeasons.getJSONObject(i)
            seasons += ShowSeason(
                id = se.optString("_id"),
                title = se.optString("title").trim(),
                countEpisodes = se.optInt("count_episodes")
            )
        }

        val activeSeason = requestedSeasonId.ifBlank { seasons.firstOrNull()?.id.orEmpty() }
        val episodes = if (activeSeason.isNotBlank()) {
            val epQuery = """
                query getShowEpisodes(${'$'}season: String!, ${'$'}page: Int!, ${'$'}limit: Int = 20) {
                  getEpisodesPaginated(season: ${'$'}season, page: {page: ${'$'}page, limit: ${'$'}limit}) {
                    data {
                      ... on ShowEpisode {
                        _id title description images
                        content { ... on Media { _id duration } }
                        show { title }
                      }
                    }
                  }
                }
            """.trimIndent()
            val epData = postGraphQL(rc, epQuery, JSONObject().put("season", activeSeason).put("page", 1).put("limit", 20))
            parseDirectEpisodes(epData.optJSONObject("getEpisodesPaginated")?.optJSONArray("data"))
        } else emptyList()

        return ShowDetailPayload(
            show = show.copy(seasonsCount = seasons.size),
            seasons = seasons,
            activeSeasonId = activeSeason,
            episodes = episodes
        )
    }

    private fun parseDirectEpisodes(arr: JSONArray?): List<VodEpisode> {
        if (arr == null) return emptyList()
        val out = mutableListOf<VodEpisode>()
        for (i in 0 until arr.length()) {
            val e = arr.getJSONObject(i)
            val content = e.optJSONObject("content")
            val mediaId = content?.optString("_id").orEmpty()
            val img = e.optJSONArray("images")?.optString(0).orEmpty()
            out += VodEpisode(
                id = e.optString("_id"),
                title = e.optString("title").trim(),
                description = e.optString("description").trim(),
                image = cropImage(img, 480, 270),
                mediaId = mediaId,
                durationSec = content?.optInt("duration") ?: 0,
                hlsUrl = if (mediaId.isNotBlank()) "https://mdstrm.com/video/$mediaId.m3u8" else "",
                showTitle = e.optJSONObject("show")?.optString("title")?.trim().orEmpty()
            )
        }
        return out
    }

    private fun getJson(url: String): String {
        val req = Request.Builder()
            .url(url)
            .header("Accept", "application/json")
            .header("Referer", "https://envivo.tvazteca.com/")
            .build()
        client.newCall(req).execute().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) error("HTTP ${resp.code} en $url")
            return body
        }
    }

    private fun postGraphQL(rc: DirectReleaseConfig, query: String, variables: JSONObject): JSONObject {
        val payload = JSONObject()
            .put("query", query)
            .put("variables", variables)
        val req = Request.Builder()
            .url(rc.graphqlUrl)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .header("Accept", "application/json")
            .header("Referer", "https://envivo.tvazteca.com/")
            .header("x-client-id", rc.clientId)
            .header("x-ott-language", "es")
            .build()
        client.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) error("GraphQL HTTP ${resp.code}")
            val env = JSONObject(raw)
            return env.optJSONObject("data") ?: error("Respuesta GraphQL vacía")
        }
    }

    private fun firstNonBlank(vararg vals: String?): String =
        vals.firstOrNull { !it.isNullOrBlank() }?.trim().orEmpty()

    private fun cropImage(raw: String, w: Int, h: Int): String {
        if (raw.isBlank() || !raw.contains("crop-platform-static.cdn.mdstrm.com")) return raw
        val base = raw.substringBefore('?')
        return "$base?auto=format,compress&fit=crop&crop=faces,center&w=$w&h=$h"
    }

    private fun parseIsoTime(raw: String): Long {
        if (raw.isBlank()) return 0L
        val patterns = listOf(
            "yyyy-MM-dd'T'HH:mm:ss.SSS'Z'",
            "yyyy-MM-dd'T'HH:mm:ss'Z'",
            "yyyy-MM-dd'T'HH:mm:ssXXX"
        )
        for (p in patterns) {
            runCatching {
                val sdf = SimpleDateFormat(p, Locale.US)
                sdf.timeZone = TimeZone.getTimeZone("UTC")
                sdf.parse(raw)?.time?.let { return it }
            }
        }
        return 0L
    }
}
