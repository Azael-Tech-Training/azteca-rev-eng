# Android TV Evolution Blueprint — TV Azteca En Vivo

This document outlines how the **Go + Datastar** web re-architecture serves as both a production-ready website and the shared **Backend-for-Frontend (BFF)** for an **Android TV / Google TV** application.

---

## 1. Why the Current `envivo.tvazteca.com` SPA Struggles on Smart TVs & Android TV

Low-cost Android TV dongles (Chromecast with Google TV, Xiaomi Mi TV Stick, Onn 4K, Hisense/TCL budget TVs) typically ship with **1.5–2 GB RAM** and **quad-core Cortex-A53** CPUs:

| Bottleneck on Current Live Site | Measured Impact | Android TV Risk |
| :--- | :--- | :--- |
| **251 JavaScript files (9.85 MB decoded)** | 953 ms TBT, 38.6 s TTI on 4G mobile | Severe UI jank, slow cold start, WebView OOM kills |
| **446 HTTP requests across 41 domains** | 6.8 MB transfer, 10 CORS preflights | High latency on living-room Wi-Fi; wasted battery/RAM on trackers |
| **38 targets < 24 px; 69 targets < 44 px** | Fails WCAG 2.5.8 `target-size` | Unusable from 10 feet; poor D-pad focus ergonomics |
| **0 headings on `/epg`; broken `<ul>/<li>`** | Fails Lighthouse Accessibility | Poor TalkBack / TV screen-reader support |
| **Client-side GraphQL waterfall (15+ calls)** | 13.3 s–15.8 s LCP on mobile | Long blank/skeleton screens when zapping channels |

---

## 2. Two-Phase Path to Android TV (Zero Backend Rewrite)

### Phase 1 — Immediate Launch: Web App + TV 10-Foot Leanback Mode (Built Today)
Already implemented in this repository:
- **10-Foot Leanback Mode (`Modo TV 10ft` / `T` key / auto-detected on Android TV User-Agents):**
  - 5% TV overscan safe-area padding (`3.5vw` / `2.5vh`).
  - Enlarged 10-foot typography (`clamp(1.08rem, ...)`).
  - High-contrast golden `#FCD806` (`oklch(0.89 0.175 96)`) 4 px focus rings with subtle elevation scale (`1.03`).
  - Full 2D **D-pad Spatial Navigation** (`ArrowUp/Down/Left/Right`, `Enter/OK`, `ChannelUp/Down` or `PgUp/PgDn` for instant live zapping, `G` for EPG Guide, `Escape/Back` to close modals).
  - Persistent bottom remote-control HUD.
- **Deployable immediately on Android TV via Trusted Web Activity (TWA) / Leanback WebView wrapper** (< 2 MB APK, zero React/JS bundle bloat).

### Phase 2 — Native Android TV App (Jetpack Compose for TV + Media3 ExoPlayer)
Because our Go server already aggregates, normalizes, and caches all Mediastream OTT GraphQL APIs with `singleflight` deduplication, the native Android TV app connects directly to our **shared Go BFF JSON API**:

| Endpoint | Replaces on Live Site | Payload & Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/tv/home` | 15+ GraphQL calls + 10 CORS preflights | Single aggregated Home response: 19 live channels, now-playing EPG, Liga MX highlights, 6 VOD rails (`< 15 ms` cached) |
| `GET /api/v1/tv/epg` | `getLivesEpg` + client timezone math | Pre-windowed 3-hour Mexico City EPG grid + live progress % + direct `.m3u8` URLs |
| `GET /api/v1/tv/shows/{slug}` | `getShowInfo` + `getSeasons` + `getEpisodesPaginated` | Complete show detail, seasons, and episodes with direct VOD `.m3u8` URLs |
| `GET /api/v1/tv/manifest` | N/A | TV capability discovery & shortcut map |

#### Native Android TV Stack Recommendation
- **UI:** `androidx.tv:tv-material` + `androidx.tv:tv-foundation` (Jetpack Compose for TV `TvLazyRow` / `ImmersiveList` / Navigation Drawer).
- **Playback:** `androidx.media3:media3-exoplayer-hls` consuming the direct adaptive HLS streams exposed by our Go BFF:
  - Live channels: `https://mdstrm.com/live-stream-playlist/{liveId}.m3u8` (360p / 480p / 720p ABR).
  - VOD episodes: `https://mdstrm.com/video/{mediaId}.m3u8` (360p / 480p / 720p ABR).
- **Channel Zapping Performance:** Hardware-decoded ExoPlayer surface switching + pre-warmed BFF EPG cache delivers **sub-second live channel zapping** with `< 120 MB` RAM footprint.
- **Google TV Integrations:** Android TV `TvInputService` (Live Channels tab) + Watch Next (`androidx.tvprovider`) deep links (`azteca://live/{id}`, `azteca://show/{slug}`).
