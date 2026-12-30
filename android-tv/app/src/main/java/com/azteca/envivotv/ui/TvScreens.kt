package com.azteca.envivotv.ui

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.LiveTv
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.azteca.envivotv.BuildConfig
import com.azteca.envivotv.data.DataSourceMode
import com.azteca.envivotv.data.HomePayload
import com.azteca.envivotv.data.LiveChannel
import com.azteca.envivotv.data.ShowDetailPayload
import com.azteca.envivotv.data.VodEpisode
import com.azteca.envivotv.data.VodShow
import com.azteca.envivotv.data.formatDuration
import com.azteca.envivotv.ui.theme.AztecaColors

@Composable
fun AztecaTvRoot(
    state: TvUiState,
    onSelectTab: (TvTab) -> Unit,
    onRefresh: () -> Unit,
    onPlayLive: (LiveChannel) -> Unit,
    onZapChannel: (Int) -> Unit,
    onPlayVod: (VodEpisode) -> Unit,
    onClosePlayer: () -> Unit,
    onOpenShow: (String, String) -> Unit,
    onCloseShow: () -> Unit,
    onChangeMode: (DataSourceMode) -> Unit,
    onChangeBffUrl: (String) -> Unit
) {
    // Fullscreen Hardware HLS Player takes over the entire TV screen
    if (state.playback != null) {
        FullscreenPlayerScreen(
            request = state.playback,
            onZapChannel = onZapChannel,
            onClose = onClosePlayer
        )
        return
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(
                Brush.radialGradient(
                    colors = listOf(AztecaColors.SurfaceRaised.copy(alpha = 0.45f), AztecaColors.Bg),
                    radius = 1200f
                )
            )
    ) {
        Row(
            modifier = Modifier
                .fillMaxSize()
                // 5% TV Overscan safe-area margin
                .padding(horizontal = 28.dp, vertical = 20.dp)
        ) {
            LeanbackSidebar(
                activeTab = state.activeTab,
                onSelectTab = onSelectTab,
                onRefresh = onRefresh
            )

            Spacer(Modifier.width(24.dp))

            Box(modifier = Modifier.weight(1f).fillMaxHeight()) {
                when {
                    state.showDetail != null -> ShowDetailScreen(
                        detail = state.showDetail,
                        loading = state.showLoading,
                        onSelectSeason = { seasonId -> onOpenShow(state.showDetail.show.slug, seasonId) },
                        onPlayEpisode = onPlayVod,
                        onBack = onCloseShow
                    )
                    state.loading && state.home == null -> LoadingState("Cargando TV Azteca En Vivo...")
                    state.error != null && state.home == null -> ErrorState(state.error, onRefresh)
                    state.activeTab == TvTab.HOME && state.home != null -> HomeTvScreen(
                        home = state.home,
                        onPlayLive = onPlayLive,
                        onPlayVod = onPlayVod,
                        onOpenShow = { slug -> onOpenShow(slug, "") }
                    )
                    state.activeTab == TvTab.EPG && state.home != null -> EpgTvScreen(
                        channels = state.home.channels,
                        onPlayLive = onPlayLive
                    )
                    state.activeTab == TvTab.CATALOG && state.home != null -> CatalogTvScreen(
                        home = state.home,
                        onOpenShow = { slug -> onOpenShow(slug, "") }
                    )
                    state.activeTab == TvTab.SETTINGS -> SettingsTvScreen(
                        state = state,
                        onChangeMode = onChangeMode,
                        onChangeBffUrl = onChangeBffUrl,
                        onRefresh = onRefresh
                    )
                }
            }
        }

        if (state.tuningMessage != null) {
            Box(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(36.dp)
                    .background(AztecaColors.SurfaceRaised, RoundedCornerShape(999.dp))
                    .border(2.dp, AztecaColors.Accent, RoundedCornerShape(999.dp))
                    .padding(horizontal = 20.dp, vertical = 10.dp)
            ) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    CircularProgressIndicator(modifier = Modifier.size(18.dp), color = AztecaColors.Accent, strokeWidth = 2.dp)
                    Text(state.tuningMessage, color = AztecaColors.Ink, fontSize = 14.sp, fontWeight = FontWeight.Bold)
                }
            }
        }
    }
}

@Composable
private fun LeanbackSidebar(
    activeTab: TvTab,
    onSelectTab: (TvTab) -> Unit,
    onRefresh: () -> Unit
) {
    Column(
        modifier = Modifier
            .width(196.dp)
            .fillMaxHeight()
            .background(AztecaColors.NavBg.copy(alpha = 0.92f), RoundedCornerShape(20.dp))
            .border(1.dp, AztecaColors.Border, RoundedCornerShape(20.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // Brand Header
        Column(modifier = Modifier.padding(horizontal = 8.dp, vertical = 8.dp)) {
            Text(
                text = "TV AZTECA",
                color = AztecaColors.Ink,
                fontSize = 20.sp,
                fontWeight = FontWeight.ExtraBold,
                letterSpacing = 0.5.sp
            )
            Text(
                text = "EN VIVO · TV",
                color = AztecaColors.Primary,
                fontSize = 12.sp,
                fontWeight = FontWeight.ExtraBold,
                letterSpacing = 1.2.sp
            )
        }

        Spacer(Modifier.height(6.dp))

        SidebarItem(Icons.Default.Home, TvTab.HOME.label, activeTab == TvTab.HOME) { onSelectTab(TvTab.HOME) }
        SidebarItem(Icons.Default.LiveTv, TvTab.EPG.label, activeTab == TvTab.EPG) { onSelectTab(TvTab.EPG) }
        SidebarItem(Icons.Default.GridView, TvTab.CATALOG.label, activeTab == TvTab.CATALOG) { onSelectTab(TvTab.CATALOG) }
        SidebarItem(Icons.Default.Settings, TvTab.SETTINGS.label, activeTab == TvTab.SETTINGS) { onSelectTab(TvTab.SETTINGS) }

        Spacer(Modifier.weight(1f))

        SidebarItem(Icons.Default.Refresh, "Actualizar", false, onClick = onRefresh)
    }
}

@Composable
private fun SidebarItem(
    icon: ImageVector,
    label: String,
    selected: Boolean,
    onClick: () -> Unit
) {
    TvFocusableCard(
        onClick = onClick,
        backgroundColor = if (selected) AztecaColors.Primary.copy(alpha = 0.22f) else Color.Transparent,
        cornerRadius = 12.dp,
        scaleOnFocus = 1.03f,
        modifier = Modifier.fillMaxWidth()
    ) { focused ->
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Icon(
                imageVector = icon,
                contentDescription = label,
                tint = when {
                    focused -> AztecaColors.Accent
                    selected -> AztecaColors.Primary
                    else -> AztecaColors.InkMuted
                },
                modifier = Modifier.size(22.dp)
            )
            Text(
                text = label,
                color = if (focused || selected) AztecaColors.Ink else AztecaColors.InkMuted,
                fontSize = 15.sp,
                fontWeight = if (selected || focused) FontWeight.Bold else FontWeight.Medium,
                maxLines = 1
            )
        }
    }
}

@Composable
private fun HomeTvScreen(
    home: HomePayload,
    onPlayLive: (LiveChannel) -> Unit,
    onPlayVod: (VodEpisode) -> Unit,
    onOpenShow: (String) -> Unit
) {
    val featured = home.channels.firstOrNull()

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(24.dp),
        contentPadding = PaddingValues(bottom = 32.dp)
    ) {
        if (featured != null) {
            item {
                FeaturedLiveBanner(
                    channel = featured,
                    totalChannels = home.channels.size,
                    sourceLabel = home.sourceLabel,
                    loadTimeMs = home.loadTimeMs,
                    onPlay = { onPlayLive(featured) }
                )
            }
        }

        // Live Channels Rail
        item {
            SectionTitle("Canales en Vivo (${home.channels.size})")
            Spacer(Modifier.height(10.dp))
            LazyRow(
                horizontalArrangement = Arrangement.spacedBy(14.dp),
                contentPadding = PaddingValues(horizontal = 4.dp, vertical = 4.dp)
            ) {
                items(home.channels, key = { it.id }) { ch ->
                    LiveChannelCard(ch, onClick = { onPlayLive(ch) })
                }
            }
        }

        // Liga MX Highlights Rail
        if (home.highlights.isNotEmpty()) {
            item {
                SectionTitle("Lo mejor de la Liga MX")
                Spacer(Modifier.height(10.dp))
                LazyRow(
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                    contentPadding = PaddingValues(horizontal = 4.dp, vertical = 4.dp)
                ) {
                    items(home.highlights, key = { it.id }) { ep ->
                        EpisodeCard(ep, onClick = { onPlayVod(ep) })
                    }
                }
            }
        }

        // Curated VOD Rails
        items(home.rails, key = { it.id }) { rail ->
            Column {
                SectionTitle(rail.name)
                Spacer(Modifier.height(10.dp))
                LazyRow(
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                    contentPadding = PaddingValues(horizontal = 4.dp, vertical = 4.dp)
                ) {
                    items(rail.shows, key = { it.id }) { show ->
                        ShowCard(show, onClick = { onOpenShow(show.slug) })
                    }
                }
            }
        }
    }
}

@Composable
private fun FeaturedLiveBanner(
    channel: LiveChannel,
    totalChannels: Int,
    sourceLabel: String,
    loadTimeMs: Long,
    onPlay: () -> Unit
) {
    val now = channel.nowPlaying()
    val next = channel.nextUp()

    TvFocusableCard(
        onClick = onPlay,
        backgroundColor = AztecaColors.Surface,
        cornerRadius = 20.dp,
        scaleOnFocus = 1.015f,
        modifier = Modifier.fillMaxWidth()
    ) { focused ->
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(
                    Brush.horizontalGradient(
                        listOf(AztecaColors.SurfaceRaised, AztecaColors.Surface)
                    )
                )
                .padding(24.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(24.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(110.dp)
                    .background(AztecaColors.Bg, RoundedCornerShape(16.dp))
                    .border(1.dp, AztecaColors.Border, RoundedCornerShape(16.dp))
                    .padding(12.dp),
                contentAlignment = Alignment.Center
            ) {
                AsyncImage(
                    model = channel.logo,
                    contentDescription = channel.name,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier.fillMaxSize()
                )
            }

            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    LivePill()
                    Text(
                        text = "${channel.name} · ${now?.timeLabel() ?: "En vivo 24/7"}",
                        color = AztecaColors.Accent,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Bold
                    )
                }
                Text(
                    text = now?.name ?: channel.name,
                    color = AztecaColors.Ink,
                    fontSize = 26.sp,
                    fontWeight = FontWeight.ExtraBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (!now?.description.isNullOrBlank()) {
                    Text(
                        text = now!!.description,
                        color = AztecaColors.InkMuted,
                        fontSize = 14.sp,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                if (next != null) {
                    Text(
                        text = "A continuación: ${next.name} (${next.timeLabel()})",
                        color = AztecaColors.Secondary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )
                }
                Text(
                    text = "$totalChannels canales listos · $sourceLabel · ${loadTimeMs} ms",
                    color = AztecaColors.InkMuted.copy(alpha = 0.75f),
                    fontSize = 12.sp
                )
            }

            Row(
                modifier = Modifier
                    .background(
                        if (focused) AztecaColors.Accent else AztecaColors.Primary,
                        RoundedCornerShape(999.dp)
                    )
                    .padding(horizontal = 22.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.PlayArrow,
                    contentDescription = null,
                    tint = if (focused) AztecaColors.AccentInk else AztecaColors.PrimaryInk
                )
                Text(
                    text = "Ver En Vivo",
                    color = if (focused) AztecaColors.AccentInk else AztecaColors.PrimaryInk,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.ExtraBold
                )
            }
        }
    }
}

@Composable
private fun LiveChannelCard(channel: LiveChannel, onClick: () -> Unit) {
    val now = channel.nowPlaying()
    val progress = now?.progressPct(System.currentTimeMillis()) ?: 0

    TvFocusableCard(
        onClick = onClick,
        backgroundColor = AztecaColors.Surface,
        cornerRadius = 14.dp,
        modifier = Modifier.width(248.dp)
    ) { _ ->
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Box(
                    modifier = Modifier
                        .size(48.dp)
                        .background(AztecaColors.Bg, RoundedCornerShape(10.dp))
                        .padding(6.dp),
                    contentAlignment = Alignment.Center
                ) {
                    AsyncImage(
                        model = channel.logo,
                        contentDescription = channel.name,
                        contentScale = ContentScale.Fit,
                        modifier = Modifier.fillMaxSize()
                    )
                }
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = channel.name,
                        color = AztecaColors.Ink,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Text(
                        text = now?.timeLabel() ?: "24/7",
                        color = AztecaColors.Accent,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )
                }
            }
            Text(
                text = now?.name ?: "Transmisión continua",
                color = AztecaColors.InkMuted,
                fontSize = 13.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(4.dp)
                    .background(Color.White.copy(alpha = 0.14f), RoundedCornerShape(999.dp))
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth((progress / 100f).coerceIn(0.05f, 1f))
                        .fillMaxHeight()
                        .background(AztecaColors.Primary, RoundedCornerShape(999.dp))
                )
            }
        }
    }
}

@Composable
private fun EpisodeCard(ep: VodEpisode, onClick: () -> Unit) {
    TvFocusableCard(
        onClick = onClick,
        backgroundColor = AztecaColors.Surface,
        cornerRadius = 14.dp,
        modifier = Modifier.width(256.dp)
    ) { _ ->
        Column {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(16f / 9f)
                    .background(AztecaColors.Bg)
            ) {
                AsyncImage(
                    model = ep.image,
                    contentDescription = ep.title,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize()
                )
                val dur = formatDuration(ep.durationSec)
                if (dur.isNotEmpty()) {
                    Text(
                        text = dur,
                        color = Color.White,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Bold,
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .padding(8.dp)
                            .background(Color.Black.copy(alpha = 0.8f), RoundedCornerShape(6.dp))
                            .padding(horizontal = 6.dp, vertical = 2.dp)
                    )
                }
            }
            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = ep.title,
                    color = AztecaColors.Ink,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                if (ep.showTitle.isNotBlank()) {
                    Text(
                        text = ep.showTitle,
                        color = AztecaColors.InkMuted,
                        fontSize = 12.sp,
                        maxLines = 1
                    )
                }
            }
        }
    }
}

@Composable
private fun ShowCard(show: VodShow, onClick: () -> Unit) {
    val imgUrl = if (show.isVertical && show.coverImage.isNotBlank()) show.coverImage else show.landscapeImage
    val cardWidth = if (show.isVertical) 168.dp else 248.dp
    val ratio = if (show.isVertical) 3f / 4f else 16f / 9f

    TvFocusableCard(
        onClick = onClick,
        backgroundColor = AztecaColors.Surface,
        cornerRadius = 14.dp,
        modifier = Modifier.width(cardWidth)
    ) { _ ->
        Column {
            AsyncImage(
                model = imgUrl,
                contentDescription = show.title,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(ratio)
                    .background(AztecaColors.Bg)
            )
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = show.title,
                    color = AztecaColors.Ink,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = if (show.seasonsCount > 0) "${show.seasonsCount} temp." else "Gratis",
                    color = AztecaColors.InkMuted,
                    fontSize = 12.sp
                )
            }
        }
    }
}

@Composable
private fun EpgTvScreen(channels: List<LiveChannel>, onPlayLive: (LiveChannel) -> Unit) {
    Column(modifier = Modifier.fillMaxSize()) {
        SectionTitle("Guía de Programación En Vivo (${channels.size} canales)")
        Text(
            text = "Presiona OK sobre cualquier canal para abrir la señal en vivo HLS a pantalla completa.",
            color = AztecaColors.InkMuted,
            fontSize = 14.sp,
            modifier = Modifier.padding(top = 4.dp, bottom = 14.dp)
        )
        LazyColumn(
            verticalArrangement = Arrangement.spacedBy(12.dp),
            contentPadding = PaddingValues(bottom = 28.dp)
        ) {
            items(channels, key = { it.id }) { ch ->
                val now = ch.nowPlaying()
                val next = ch.nextUp()
                val progress = now?.progressPct(System.currentTimeMillis()) ?: 0

                TvFocusableCard(
                    onClick = { onPlayLive(ch) },
                    backgroundColor = AztecaColors.Surface,
                    cornerRadius = 14.dp,
                    scaleOnFocus = 1.015f,
                    modifier = Modifier.fillMaxWidth()
                ) { _ ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(16.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(56.dp)
                                .background(AztecaColors.Bg, RoundedCornerShape(12.dp))
                                .padding(6.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            AsyncImage(
                                model = ch.logo,
                                contentDescription = ch.name,
                                contentScale = ContentScale.Fit,
                                modifier = Modifier.fillMaxSize()
                            )
                        }

                        Column(modifier = Modifier.weight(1.3f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                LivePill()
                                Text(ch.name, color = AztecaColors.Accent, fontSize = 13.sp, fontWeight = FontWeight.Bold)
                            }
                            Text(
                                text = now?.name ?: ch.name,
                                color = AztecaColors.Ink,
                                fontSize = 17.sp,
                                fontWeight = FontWeight.Bold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Text(
                                text = now?.timeLabel() ?: "En vivo 24/7",
                                color = AztecaColors.InkMuted,
                                fontSize = 12.sp
                            )
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(0.75f)
                                    .height(4.dp)
                                    .background(Color.White.copy(alpha = 0.14f), RoundedCornerShape(999.dp))
                            ) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth((progress / 100f).coerceIn(0.05f, 1f))
                                        .fillMaxHeight()
                                        .background(AztecaColors.Primary, RoundedCornerShape(999.dp))
                                )
                            }
                        }

                        Column(modifier = Modifier.weight(0.9f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text("SIGUIENTE", color = AztecaColors.InkMuted, fontSize = 11.sp, fontWeight = FontWeight.Bold)
                            Text(
                                text = next?.name ?: "Programación continua",
                                color = AztecaColors.Ink,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            if (next != null) {
                                Text(next.timeLabel(), color = AztecaColors.Secondary, fontSize = 12.sp)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CatalogTvScreen(home: HomePayload, onOpenShow: (String) -> Unit) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(22.dp),
        contentPadding = PaddingValues(bottom = 32.dp)
    ) {
        item { SectionTitle("Catálogo Bajo Demanda (${home.rails.size} categorías)") }
        items(home.rails, key = { it.id }) { rail ->
            Column {
                Text(rail.name, color = AztecaColors.Accent, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                Spacer(Modifier.height(10.dp))
                LazyRow(
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                    contentPadding = PaddingValues(horizontal = 4.dp, vertical = 4.dp)
                ) {
                    items(rail.shows, key = { it.id }) { show ->
                        ShowCard(show, onClick = { onOpenShow(show.slug) })
                    }
                }
            }
        }
    }
}

@Composable
private fun ShowDetailScreen(
    detail: ShowDetailPayload,
    loading: Boolean,
    onSelectSeason: (String) -> Unit,
    onPlayEpisode: (VodEpisode) -> Unit,
    onBack: () -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(18.dp),
        contentPadding = PaddingValues(bottom = 32.dp)
    ) {
        item {
            Row(horizontalArrangement = Arrangement.spacedBy(20.dp), verticalAlignment = Alignment.Top) {
                AsyncImage(
                    model = detail.show.landscapeImage,
                    contentDescription = detail.show.title,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .width(340.dp)
                        .aspectRatio(16f / 9f)
                        .clip(RoundedCornerShape(16.dp))
                        .background(AztecaColors.Surface)
                )
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    TvFocusableCard(onClick = onBack, backgroundColor = AztecaColors.SurfaceRaised, cornerRadius = 10.dp) {
                        Text("← Volver", color = AztecaColors.Ink, fontSize = 14.sp, fontWeight = FontWeight.Bold, modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp))
                    }
                    Text(detail.show.title, color = AztecaColors.Ink, fontSize = 26.sp, fontWeight = FontWeight.ExtraBold)
                    if (detail.show.description.isNotBlank()) {
                        Text(detail.show.description, color = AztecaColors.InkMuted, fontSize = 14.sp, maxLines = 4, overflow = TextOverflow.Ellipsis)
                    }
                    if (detail.episodes.isNotEmpty()) {
                        TvFocusableCard(
                            onClick = { onPlayEpisode(detail.episodes.first()) },
                            backgroundColor = AztecaColors.Primary,
                            cornerRadius = 999.dp
                        ) {
                            Text(
                                text = "▶ Reproducir último episodio",
                                color = AztecaColors.PrimaryInk,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.ExtraBold,
                                modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp)
                            )
                        }
                    }
                }
            }
        }

        if (detail.seasons.isNotEmpty()) {
            item {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    items(detail.seasons, key = { it.id }) { se ->
                        val active = se.id == detail.activeSeasonId
                        TvFocusableCard(
                            onClick = { onSelectSeason(se.id) },
                            backgroundColor = if (active) AztecaColors.Primary else AztecaColors.SurfaceRaised,
                            cornerRadius = 999.dp
                        ) {
                            Text(
                                text = "${se.title} (${se.countEpisodes})",
                                color = if (active) AztecaColors.PrimaryInk else AztecaColors.Ink,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Bold,
                                modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp)
                            )
                        }
                    }
                }
            }
        }

        if (loading) {
            item { CircularProgressIndicator(color = AztecaColors.Accent) }
        } else {
            item {
                SectionTitle("Episodios (${detail.episodes.size})")
                Spacer(Modifier.height(10.dp))
                LazyRow(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    items(detail.episodes, key = { it.id }) { ep ->
                        EpisodeCard(ep, onClick = { onPlayEpisode(ep) })
                    }
                }
            }
        }
    }
}

@Composable
private fun SettingsTvScreen(
    state: TvUiState,
    onChangeMode: (DataSourceMode) -> Unit,
    onChangeBffUrl: (String) -> Unit,
    onRefresh: () -> Unit
) {
    var draftUrl by remember(state.bffUrl) { mutableStateOf(state.bffUrl) }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        contentPadding = PaddingValues(bottom = 32.dp)
    ) {
        item {
            SectionTitle("Ajustes de Origen de Datos y Diagnóstico")
            Text(
                text = "Elige si el televisor consulta TV Azteca directamente (IP mexicana, los 17 canales completos) o a través de tu servidor Go BFF.",
                color = AztecaColors.InkMuted,
                fontSize = 14.sp,
                modifier = Modifier.padding(top = 4.dp)
            )
        }

        items(DataSourceMode.entries) { mode ->
            val selected = state.dataSourceMode == mode
            TvFocusableCard(
                onClick = { onChangeMode(mode) },
                backgroundColor = if (selected) AztecaColors.SurfaceRaised else AztecaColors.Surface,
                cornerRadius = 14.dp,
                scaleOnFocus = 1.015f,
                modifier = Modifier.fillMaxWidth()
            ) { _ ->
                Row(
                    modifier = Modifier.fillMaxWidth().padding(18.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(mode.label, color = AztecaColors.Ink, fontSize = 17.sp, fontWeight = FontWeight.Bold)
                        Text(mode.subtitle, color = AztecaColors.InkMuted, fontSize = 13.sp)
                    }
                    Text(
                        text = if (selected) "ACTIVO" else "Seleccionar",
                        color = if (selected) AztecaColors.Primary else AztecaColors.Accent,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.ExtraBold
                    )
                }
            }
        }

        item {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(AztecaColors.Surface, RoundedCornerShape(14.dp))
                    .border(1.dp, AztecaColors.Border, RoundedCornerShape(14.dp))
                    .padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text("URL del Go BFF (producción o LAN local)", color = AztecaColors.Ink, fontSize = 15.sp, fontWeight = FontWeight.Bold)
                OutlinedTextField(
                    value = draftUrl,
                    onValueChange = { draftUrl = it },
                    singleLine = true,
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedTextColor = AztecaColors.Ink,
                        unfocusedTextColor = AztecaColors.Ink,
                        focusedBorderColor = AztecaColors.Accent,
                        unfocusedBorderColor = AztecaColors.Border
                    ),
                    modifier = Modifier.fillMaxWidth()
                )
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    TvFocusableCard(onClick = { onChangeBffUrl(draftUrl) }, backgroundColor = AztecaColors.Primary, cornerRadius = 10.dp) {
                        Text("Guardar URL", color = AztecaColors.PrimaryInk, fontWeight = FontWeight.Bold, modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp))
                    }
                    TvFocusableCard(
                        onClick = {
                            draftUrl = BuildConfig.DEFAULT_BFF_URL
                            onChangeBffUrl(BuildConfig.DEFAULT_BFF_URL)
                        },
                        backgroundColor = AztecaColors.SurfaceRaised,
                        cornerRadius = 10.dp
                    ) {
                        Text("Restaurar azteca.alacranium.com", color = AztecaColors.Ink, fontWeight = FontWeight.Bold, modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp))
                    }
                    TvFocusableCard(onClick = onRefresh, backgroundColor = AztecaColors.SurfaceRaised, cornerRadius = 10.dp) {
                        Text("Recargar ahora", color = AztecaColors.Accent, fontWeight = FontWeight.Bold, modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp))
                    }
                }
            }
        }

        item {
            val h = state.home
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(AztecaColors.Surface, RoundedCornerShape(14.dp))
                    .border(1.dp, AztecaColors.Border, RoundedCornerShape(14.dp))
                    .padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text("Telemetría de la Sesión", color = AztecaColors.Accent, fontSize = 15.sp, fontWeight = FontWeight.Bold)
                Text("Origen activo: ${h?.sourceLabel ?: state.dataSourceMode.label}", color = AztecaColors.Ink, fontSize = 13.sp)
                Text("Canales en vivo cargados: ${h?.channels?.size ?: 0}", color = AztecaColors.InkMuted, fontSize = 13.sp)
                Text("Rieles VOD cargados: ${h?.rails?.size ?: 0} · Highlights: ${h?.highlights?.size ?: 0}", color = AztecaColors.InkMuted, fontSize = 13.sp)
                Text("Tiempo de carga inicial: ${h?.loadTimeMs ?: 0} ms · Reproductor: AndroidX Media3 ExoPlayer HLS", color = AztecaColors.InkMuted, fontSize = 13.sp)
            }
        }
    }
}

@Composable
private fun TvFocusableCard(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    backgroundColor: Color = AztecaColors.Surface,
    cornerRadius: androidx.compose.ui.unit.Dp = 14.dp,
    scaleOnFocus: Float = 1.04f,
    content: @Composable (Boolean) -> Unit
) {
    val interactionSource = remember { MutableInteractionSource() }
    val focused by interactionSource.collectIsFocusedAsState()
    val scale by animateFloatAsState(if (focused) scaleOnFocus else 1f, label = "tvFocusScale")
    val shape = RoundedCornerShape(cornerRadius)

    Box(
        modifier = modifier
            .scale(scale)
            .clip(shape)
            .background(backgroundColor, shape)
            .border(
                border = BorderStroke(
                    width = if (focused) 3.dp else 1.dp,
                    color = if (focused) AztecaColors.Accent else AztecaColors.Border
                ),
                shape = shape
            )
            .focusable(interactionSource = interactionSource)
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick)
    ) {
        content(focused)
    }
}

@Composable
private fun LivePill() {
    Row(
        modifier = Modifier
            .background(AztecaColors.LiveRed, RoundedCornerShape(999.dp))
            .padding(horizontal = 8.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Box(modifier = Modifier.size(6.dp).background(Color.White, CircleShape))
        Spacer(Modifier.width(5.dp))
        Text("EN VIVO", color = Color.White, fontSize = 10.sp, fontWeight = FontWeight.ExtraBold)
    }
}

@Composable
private fun SectionTitle(text: String) {
    Text(
        text = text,
        color = AztecaColors.Ink,
        fontSize = 21.sp,
        fontWeight = FontWeight.ExtraBold
    )
}

@Composable
private fun LoadingState(message: String) {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(14.dp)) {
            CircularProgressIndicator(color = AztecaColors.Accent, strokeWidth = 4.dp)
            Text(message, color = AztecaColors.InkMuted, fontSize = 16.sp)
        }
    }
}

@Composable
private fun ErrorState(message: String, onRetry: () -> Unit) {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(
            modifier = Modifier
                .background(AztecaColors.Surface, RoundedCornerShape(16.dp))
                .border(1.dp, AztecaColors.LiveRed, RoundedCornerShape(16.dp))
                .padding(28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Text("Error de conexión", color = AztecaColors.Accent, fontSize = 22.sp, fontWeight = FontWeight.Bold)
            Text(message, color = AztecaColors.Ink, fontSize = 15.sp)
            TvFocusableCard(onClick = onRetry, backgroundColor = AztecaColors.Primary, cornerRadius = 999.dp) {
                Text("Reintentar", color = AztecaColors.PrimaryInk, fontWeight = FontWeight.ExtraBold, modifier = Modifier.padding(horizontal = 24.dp, vertical = 12.dp))
            }
        }
    }
}
