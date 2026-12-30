package com.azteca.envivotv

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import com.azteca.envivotv.ui.AztecaTvRoot
import com.azteca.envivotv.ui.AztecaViewModel
import com.azteca.envivotv.ui.TvTab

class MainActivity : ComponentActivity() {
    private val vm: AztecaViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            val state by vm.state.collectAsState()

            // Natural TV Remote Back button hierarchy: Player -> Show Detail -> Home
            BackHandler(enabled = state.playback != null || state.showDetail != null || state.activeTab != TvTab.HOME) {
                when {
                    state.playback != null -> vm.closePlayer()
                    state.showDetail != null -> vm.closeShow()
                    state.activeTab != TvTab.HOME -> vm.selectTab(TvTab.HOME)
                }
            }

            AztecaTvRoot(
                state = state,
                onSelectTab = vm::selectTab,
                onRefresh = vm::refreshHome,
                onPlayLive = vm::playLiveChannel,
                onZapChannel = vm::zapChannel,
                onPlayVod = vm::playVodEpisode,
                onClosePlayer = vm::closePlayer,
                onOpenShow = vm::openShow,
                onCloseShow = vm::closeShow,
                onChangeMode = vm::setDataSourceMode,
                onChangeBffUrl = vm::setBffUrl
            )
        }
    }
}
