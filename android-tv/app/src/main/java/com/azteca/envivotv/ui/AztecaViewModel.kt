package com.azteca.envivotv.ui

import android.app.Application
import android.content.Context
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.azteca.envivotv.BuildConfig
import com.azteca.envivotv.data.AztecaRepository
import com.azteca.envivotv.data.DataSourceMode
import com.azteca.envivotv.data.HomePayload
import com.azteca.envivotv.data.LiveChannel
import com.azteca.envivotv.data.PlaybackRequest
import com.azteca.envivotv.data.ShowDetailPayload
import com.azteca.envivotv.data.VodEpisode
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

enum class TvTab(val label: String) {
    HOME("Inicio"),
    EPG("Guía En Vivo"),
    CATALOG("Catálogo"),
    SETTINGS("Ajustes")
}

data class TvUiState(
    val activeTab: TvTab = TvTab.HOME,
    val dataSourceMode: DataSourceMode = DataSourceMode.DIRECT_MX,
    val bffUrl: String = BuildConfig.DEFAULT_BFF_URL,
    val loading: Boolean = true,
    val error: String? = null,
    val home: HomePayload? = null,
    val showDetail: ShowDetailPayload? = null,
    val showLoading: Boolean = false,
    val playback: PlaybackRequest? = null,
    val tuningMessage: String? = null
)

class AztecaViewModel(app: Application) : AndroidViewModel(app) {
    private val prefs = app.getSharedPreferences("azteca_tv_prefs", Context.MODE_PRIVATE)
    private val repo = AztecaRepository()

    private val _state = MutableStateFlow(
        TvUiState(
            dataSourceMode = runCatching {
                DataSourceMode.valueOf(prefs.getString("mode", DataSourceMode.DIRECT_MX.name)!!)
            }.getOrDefault(DataSourceMode.DIRECT_MX),
            bffUrl = prefs.getString("bff_url", BuildConfig.DEFAULT_BFF_URL) ?: BuildConfig.DEFAULT_BFF_URL
        )
    )
    val state: StateFlow<TvUiState> = _state.asStateFlow()

    init {
        refreshHome()
    }

    fun selectTab(tab: TvTab) {
        _state.update { it.copy(activeTab = tab, showDetail = null) }
    }

    fun setDataSourceMode(mode: DataSourceMode) {
        prefs.edit().putString("mode", mode.name).apply()
        _state.update { it.copy(dataSourceMode = mode, showDetail = null) }
        refreshHome()
    }

    fun setBffUrl(url: String) {
        val clean = url.trim().ifBlank { BuildConfig.DEFAULT_BFF_URL }
        prefs.edit().putString("bff_url", clean).apply()
        _state.update { it.copy(bffUrl = clean) }
        if (_state.value.dataSourceMode == DataSourceMode.GO_BFF) {
            refreshHome()
        }
    }

    fun refreshHome() {
        val st = _state.value
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            runCatching { repo.loadHome(st.dataSourceMode, st.bffUrl) }
                .onSuccess { payload ->
                    _state.update { it.copy(loading = false, home = payload, error = null) }
                }
                .onFailure { err ->
                    _state.update {
                        it.copy(
                            loading = false,
                            error = err.message ?: "No se pudo conectar con TV Azteca En Vivo."
                        )
                    }
                }
        }
    }

    fun playLiveChannel(channel: LiveChannel) {
        val st = _state.value
        val channels = st.home?.channels.orEmpty()
        val idx = channels.indexOfFirst { it.id == channel.id }
        val nowTitle = channel.nowPlaying()?.name ?: "Transmisión en vivo 24/7"

        viewModelScope.launch {
            _state.update { it.copy(tuningMessage = "Sintonizando ${channel.name}...") }
            val signedUrl = runCatching {
                repo.resolveLiveStreamUrl(st.dataSourceMode, st.bffUrl, channel)
            }.getOrDefault(channel.hlsUrl)

            _state.update {
                it.copy(
                    tuningMessage = null,
                    playback = PlaybackRequest(
                        title = channel.name,
                        subtitle = nowTitle,
                        hlsUrl = signedUrl,
                        isLive = true,
                        channelIndex = idx
                    )
                )
            }
        }
    }

    fun zapChannel(delta: Int) {
        val channels = _state.value.home?.channels.orEmpty()
        if (channels.isEmpty()) return
        val currentIdx = _state.value.playback?.channelIndex ?: 0
        val nextIdx = (currentIdx + delta + channels.size) % channels.size
        playLiveChannel(channels[nextIdx])
    }

    fun playVodEpisode(episode: VodEpisode) {
        if (episode.hlsUrl.isBlank()) return
        _state.update {
            it.copy(
                playback = PlaybackRequest(
                    title = episode.title,
                    subtitle = episode.showTitle.ifBlank { "TV Azteca Bajo Demanda" },
                    hlsUrl = episode.hlsUrl,
                    isLive = false,
                    channelIndex = -1
                )
            )
        }
    }

    fun closePlayer() {
        _state.update { it.copy(playback = null, tuningMessage = null) }
    }

    fun openShow(slug: String, seasonId: String = "") {
        val st = _state.value
        viewModelScope.launch {
            _state.update { it.copy(showLoading = true, error = null) }
            runCatching { repo.loadShowDetail(st.dataSourceMode, st.bffUrl, slug, seasonId) }
                .onSuccess { detail ->
                    _state.update { it.copy(showLoading = false, showDetail = detail) }
                }
                .onFailure { err ->
                    _state.update { it.copy(showLoading = false, error = err.message) }
                }
        }
    }

    fun closeShow() {
        _state.update { it.copy(showDetail = null) }
    }
}
