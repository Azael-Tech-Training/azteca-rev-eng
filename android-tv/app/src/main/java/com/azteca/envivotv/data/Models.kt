package com.azteca.envivotv.data

enum class DataSourceMode(val label: String, val subtitle: String) {
    DIRECT_MX(
        "Directo TV Azteca (Recomendado en México)",
        "Usa la IP local de tu televisor para recibir los 17 canales (Azteca UNO, Azteca 7, ADN 40) sin geobloqueo."
    ),
    GO_BFF(
        "Go BFF (azteca.alacranium.com / Servidor propio)",
        "Consume el API agregado /api/v1/tv/* de tu backend Go + Datastar desplegado en Coolify o red local."
    )
}

data class ScheduleItem(
    val id: String,
    val name: String,
    val description: String,
    val startMs: Long,
    val endMs: Long,
    val current: Boolean,
    val dvr: Boolean
) {
    fun timeLabel(): String = formatRange(startMs, endMs)
    fun progressPct(nowMs: Long): Int {
        if (endMs <= startMs) return 0
        val p = ((nowMs - startMs).toDouble() / (endMs - startMs).toDouble() * 100.0).toInt()
        return p.coerceIn(0, 100)
    }
}

data class LiveChannel(
    val id: String,
    val name: String,
    val logo: String,
    val hlsUrl: String,
    val schedules: List<ScheduleItem>
) {
    fun nowPlaying(nowMs: Long = System.currentTimeMillis()): ScheduleItem? {
        return schedules.firstOrNull { nowMs in it.startMs until it.endMs }
            ?: schedules.firstOrNull { it.current }
            ?: schedules.firstOrNull()
    }

    fun nextUp(nowMs: Long = System.currentTimeMillis()): ScheduleItem? {
        val current = nowPlaying(nowMs)
        return schedules.firstOrNull { it.startMs >= (current?.endMs ?: nowMs) }
    }
}

data class VodEpisode(
    val id: String,
    val title: String,
    val description: String,
    val image: String,
    val mediaId: String,
    val durationSec: Int,
    val hlsUrl: String,
    val showTitle: String
)

data class VodShow(
    val id: String,
    val slug: String,
    val title: String,
    val description: String,
    val landscapeImage: String,
    val coverImage: String,
    val seasonsCount: Int,
    val isVertical: Boolean,
    val yearRelease: String = "",
    val rating: String = "",
    val categories: List<String> = emptyList()
)

data class VodRail(
    val id: String,
    val name: String,
    val slug: String,
    val shows: List<VodShow>
)

data class HomePayload(
    val channels: List<LiveChannel>,
    val highlights: List<VodEpisode>,
    val rails: List<VodRail>,
    val loadTimeMs: Long,
    val sourceLabel: String
)

data class ShowSeason(
    val id: String,
    val title: String,
    val countEpisodes: Int
)

data class ShowDetailPayload(
    val show: VodShow,
    val seasons: List<ShowSeason>,
    val activeSeasonId: String,
    val episodes: List<VodEpisode>
)

data class PlaybackRequest(
    val title: String,
    val subtitle: String,
    val hlsUrl: String,
    val isLive: Boolean,
    val channelIndex: Int = -1
)

fun formatRange(startMs: Long, endMs: Long): String {
    if (startMs <= 0L || endMs <= 0L) return "En vivo 24/7"
    val fmt = java.text.SimpleDateFormat("h:mm a", java.util.Locale("es", "MX"))
    fmt.timeZone = java.util.TimeZone.getDefault()
    return "${fmt.format(java.util.Date(startMs))} – ${fmt.format(java.util.Date(endMs))}"
}

fun formatDuration(sec: Int): String {
    if (sec <= 0) return ""
    val h = sec / 3600
    val m = (sec % 3600) / 60
    val s = sec % 60
    return if (h > 0) String.format("%d:%02d:%02d", h, m, s) else String.format("%d:%02d", m, s)
}
