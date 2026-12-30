package com.azteca.envivotv.ui

import android.app.Activity
import android.view.KeyEvent
import android.view.WindowManager
import androidx.annotation.OptIn
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.hls.HlsMediaSource
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import com.azteca.envivotv.data.PlaybackRequest
import com.azteca.envivotv.ui.theme.AztecaColors
import kotlinx.coroutines.delay

@OptIn(UnstableApi::class)
@Composable
fun FullscreenPlayerScreen(
    request: PlaybackRequest,
    onZapChannel: (Int) -> Unit,
    onClose: () -> Unit
) {
    val context = LocalContext.current
    val focusRequester = remember { FocusRequester() }
    var isBuffering by remember { mutableStateOf(true) }
    var isPaused by remember { mutableStateOf(false) }
    var playerError by remember { mutableStateOf<String?>(null) }
    var showOsd by remember { mutableStateOf(true) }
    var osdTick by remember { mutableLongStateOf(0L) }

    // Keep television screen awake while playing video
    DisposableEffect(Unit) {
        val window = (context as? Activity)?.window
        window?.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        onDispose {
            window?.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        }
    }

    val httpFactory = remember {
        DefaultHttpDataSource.Factory()
            .setUserAgent("Mozilla/5.0 (Linux; Android TV) AztecaEnVivoTV/1.0")
            .setDefaultRequestProperties(mapOf("Referer" to "https://envivo.tvazteca.com/"))
            .setAllowCrossProtocolRedirects(true)
    }

    val exoPlayer = remember {
        ExoPlayer.Builder(context).build().apply {
            playWhenReady = true
        }
    }

    DisposableEffect(exoPlayer) {
        val listener = object : Player.Listener {
            override fun onPlaybackStateChanged(playbackState: Int) {
                isBuffering = playbackState == Player.STATE_BUFFERING
                if (playbackState == Player.STATE_READY) {
                    playerError = null
                }
            }

            override fun onIsPlayingChanged(isPlaying: Boolean) {
                isPaused = !isPlaying && exoPlayer.playbackState == Player.STATE_READY
            }

            override fun onPlayerError(error: PlaybackException) {
                isBuffering = false
                playerError = "Error de reproducción (${error.errorCodeName}): ${error.localizedMessage ?: "Señal no disponible"}"
                showOsd = true
            }
        }
        exoPlayer.addListener(listener)
        onDispose {
            exoPlayer.removeListener(listener)
            exoPlayer.release()
        }
    }

    // Load or retune HLS stream whenever request.hlsUrl changes
    LaunchedEffect(request.hlsUrl) {
        isBuffering = true
        playerError = null
        showOsd = true
        osdTick = System.currentTimeMillis()

        val mediaSource = HlsMediaSource.Factory(httpFactory)
            .setAllowChunklessPreparation(true)
            .createMediaSource(MediaItem.fromUri(request.hlsUrl))
        exoPlayer.setMediaSource(mediaSource)
        exoPlayer.prepare()
        exoPlayer.playWhenReady = true
    }

    // Auto-hide TV OSD after 4.5 seconds while playing
    LaunchedEffect(osdTick, isPaused, playerError) {
        if (!isPaused && playerError == null) {
            delay(4500)
            showOsd = false
        }
    }

    LaunchedEffect(Unit) {
        runCatching { focusRequester.requestFocus() }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black)
            .focusRequester(focusRequester)
            .focusable()
            .onPreviewKeyEvent { keyEvent ->
                if (keyEvent.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                when (keyEvent.nativeKeyEvent.keyCode) {
                    KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_ESCAPE -> {
                        onClose()
                        true
                    }
                    KeyEvent.KEYCODE_CHANNEL_UP, KeyEvent.KEYCODE_DPAD_UP -> {
                        if (request.isLive) {
                            onZapChannel(-1)
                            true
                        } else {
                            showOsd = true
                            osdTick = System.currentTimeMillis()
                            true
                        }
                    }
                    KeyEvent.KEYCODE_CHANNEL_DOWN, KeyEvent.KEYCODE_DPAD_DOWN -> {
                        if (request.isLive) {
                            onZapChannel(1)
                            true
                        } else {
                            showOsd = true
                            osdTick = System.currentTimeMillis()
                            true
                        }
                    }
                    KeyEvent.KEYCODE_DPAD_LEFT -> {
                        if (!request.isLive) {
                            exoPlayer.seekTo((exoPlayer.currentPosition - 15_000L).coerceAtLeast(0L))
                        }
                        showOsd = true
                        osdTick = System.currentTimeMillis()
                        true
                    }
                    KeyEvent.KEYCODE_DPAD_RIGHT -> {
                        if (!request.isLive) {
                            exoPlayer.seekTo(exoPlayer.currentPosition + 15_000L)
                        }
                        showOsd = true
                        osdTick = System.currentTimeMillis()
                        true
                    }
                    KeyEvent.KEYCODE_DPAD_CENTER,
                    KeyEvent.KEYCODE_ENTER,
                    KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE,
                    KeyEvent.KEYCODE_SPACE -> {
                        if (exoPlayer.isPlaying) exoPlayer.pause() else exoPlayer.play()
                        showOsd = true
                        osdTick = System.currentTimeMillis()
                        true
                    }
                    else -> false
                }
            }
    ) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { ctx ->
                PlayerView(ctx).apply {
                    player = exoPlayer
                    useController = false
                    resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                    setBackgroundColor(android.graphics.Color.BLACK)
                }
            }
        )

        if (isBuffering && playerError == null) {
            CircularProgressIndicator(
                modifier = Modifier
                    .align(Alignment.Center)
                    .size(56.dp),
                color = AztecaColors.Accent,
                strokeWidth = 5.dp
            )
        }

        if (playerError != null) {
            Column(
                modifier = Modifier
                    .align(Alignment.Center)
                    .background(AztecaColors.Surface.copy(alpha = 0.94f), RoundedCornerShape(16.dp))
                    .padding(28.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Text(
                    text = "No se pudo reproducir la señal",
                    color = AztecaColors.Accent,
                    fontSize = 22.sp,
                    fontWeight = FontWeight.Bold
                )
                Text(
                    text = playerError.orEmpty(),
                    color = AztecaColors.Ink,
                    fontSize = 15.sp
                )
                Text(
                    text = "Presiona ATRÁS para volver o ↑ / ↓ para cambiar de canal.",
                    color = AztecaColors.InkMuted,
                    fontSize = 14.sp
                )
            }
        }

        AnimatedVisibility(
            visible = showOsd,
            enter = fadeIn(),
            exit = fadeOut(),
            modifier = Modifier.align(Alignment.BottomCenter)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(
                        Brush.verticalGradient(
                            colors = listOf(Color.Transparent, AztecaColors.Bg.copy(alpha = 0.94f))
                        )
                    )
                    .padding(horizontal = 48.dp, vertical = 32.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if (request.isLive) {
                        Row(
                            modifier = Modifier
                                .background(AztecaColors.LiveRed, RoundedCornerShape(999.dp))
                                .padding(horizontal = 12.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(8.dp)
                                    .background(Color.White, CircleShape)
                            )
                            Spacer(Modifier.width(6.dp))
                            Text("EN VIVO", color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.ExtraBold)
                        }
                        Spacer(Modifier.width(12.dp))
                    }
                    if (isPaused) {
                        Text(
                            text = "PAUSADO",
                            color = AztecaColors.Accent,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Bold
                        )
                    }
                }
                Text(
                    text = request.title,
                    color = AztecaColors.Ink,
                    fontSize = 28.sp,
                    fontWeight = FontWeight.ExtraBold
                )
                Text(
                    text = request.subtitle,
                    color = AztecaColors.InkMuted,
                    fontSize = 16.sp
                )
                Text(
                    text = if (request.isLive) {
                        "↑ / ↓ o CH+/CH- Cambiar canal   ·   OK Pausa / Mostrar info   ·   Atrás Salir"
                    } else {
                        "← / → ±15s   ·   OK Pausa / Reanudar   ·   Atrás Salir"
                    },
                    color = AztecaColors.Accent,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
        }
    }
}
