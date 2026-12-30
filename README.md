# TV Azteca En Vivo — Go + Datastar Re-Architecture (Web & Android TV Ready)

A high-performance, WCAG 2.1 AA-compliant, Android TV 10-foot-ready re-architecture of [envivo.tvazteca.com](https://envivo.tvazteca.com/) built with **Go + Datastar SSE** and **real-time HTTP upstream aggregation** (zero static JSON data dumps).

## Key Highlights

- **Real-Time HTTP Upstream BFF (`internal/upstream`):** Dynamically discovers TV Azteca's live Mediastream OTT configuration (`release.json`), fetches all 19 live linear/FAST channels, 24-hour EPG schedules, VOD categories, shows, seasons, and episodes concurrently over GraphQL with TTL caching, `singleflight` request deduplication, `?refresh=1` force refresh, and explicit WAF/redirect detection (never bypasses anti-bot gates).
- **Server-Driven HTML + Datastar SSE (`internal/web`):** Renders semantic HTML with windowed 3-hour Mexico City EPG timelines, native `<dialog>` modals loaded on demand over compressed SSE, and lazy-mounted adaptive HLS playback (zero eager trackers or 251-script JS waterfalls).
- **Android TV 10-Foot Leanback Ready:** Built-in `Modo TV 10ft` (`T` key or auto-detected on Android TV), 5% overscan safe area, high-contrast `#FCD806` D-pad focus rings, 2D spatial arrow navigation, instant `PgUp/PgDn` channel zapping, and shared `/api/v1/tv/*` JSON BFF endpoints with direct `.m3u8` HLS streams for Jetpack Compose for TV + Media3 ExoPlayer.

## Quick Start

```bash
go run ./cmd/server
# Open http://localhost:8085
```

### Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8085` | HTTP listen port |
| `AZTECA_OTT_BOOTSTRAP_URL` | `https://next.platform.mediastre.am/ott?domain=envivo.tvazteca.com` | Dynamic OTT release discovery URL |
| `AZTECA_GRAPHQL_URL` | *(auto-discovered)* | Optional override for Mediastream GraphQL endpoint |
| `AZTECA_CLIENT_ID` | *(auto-discovered)* | Optional override for `x-client-id` header |
| `AZTECA_CACHE_TTL` | `2m` | EPG TTL cache duration (catalog uses `3×`) |
| `UPSTREAM_AUTH_HEADER` | *(empty)* | Optional `Authorization` header for authorized upstreams |

## Stakeholder Deliverables

- [benchmarks/STAKEHOLDER_REPORT.md](benchmarks/STAKEHOLDER_REPORT.md) — Millisecond-level audit of live `envivo.tvazteca.com` vs. Go + Datastar prototype + Quick Wins & Re-Architecture roadmap.
- [docs/ANDROID_TV_ARCHITECTURE.md](docs/ANDROID_TV_ARCHITECTURE.md) — Two-phase blueprint from Web 10-foot Leanback Mode to Native Android TV (Compose for TV + Media3 ExoPlayer).
- `benchmarks/comparison-summary.json` — Raw Lighthouse Desktop & Mobile 4G comparison data.
