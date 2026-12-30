# Stakeholder Performance, Accessibility & Android TV Readiness Report: `envivo.tvazteca.com`

**Scope:** Live OTT streaming & programming guide flow on [envivo.tvazteca.com](https://envivo.tvazteca.com/):
1. **Home Hub (Live Stage + EPG + VOD Rails)** — `https://envivo.tvazteca.com/`
2. **Live Programming Guide (EPG)** — `https://envivo.tvazteca.com/epg`

**Goal:** Quantify why the current production SPA is slow on mobile and unsuitable for low-RAM Android TV hardware, and demonstrate a rebuilt **Go + Datastar SSE** platform (with a shared `/api/v1/tv/*` JSON BFF + 10-foot Leanback D-pad mode) powered by **real-time HTTP upstream data** from TV Azteca's live Mediastream GraphQL APIs.

---

## 1. Executive Summary (Google Lighthouse — Desktop & Mobile 4G)

All 8 runs were executed with Google Lighthouse CLI (`mainDocumentUrl === requestedUrl` verified across every run — zero WAF/redirect distortion). For fair comparison, production CDN estimates add `+50–100 ms` network TTFB to local Go server measurements.

### Home (`/`) — Live `envivo.tvazteca.com` vs. Go + Datastar Re-Architecture

| Metric | Live Desktop | Rebuilt Desktop (Local / Est. Prod) | Live Mobile 4G | Rebuilt Mobile 4G (Local / Est. Prod) | Improvement (Mobile 4G) |
| :--- | ---: | ---: | ---: | ---: | :--- |
| **Lighthouse Performance** | **60 / 100** | **100 / 100** | **31 / 100** | **100 / 100** | **+69 pts** |
| **Lighthouse Accessibility** | 85 / 100 | **100 / 100** | 87 / 100 | **100 / 100** | **+13 pts** |
| **Lighthouse Best Practices** | 73 / 100 | **100 / 100** | 73 / 100 | **100 / 100** | **+27 pts** |
| **Lighthouse SEO** | 100 / 100 | **100 / 100** | 100 / 100 | **100 / 100** | Maintained |
| **Server TTFB** | 369 ms | 3 ms (~60–100 ms prod) | 334 ms | 3 ms (~60–100 ms prod) | **~4× faster (prod)** |
| **First Contentful Paint (FCP)** | 1,140 ms | 206 ms (~300 ms prod) | 2,398 ms | 751 ms (~850 ms prod) | **~3× faster** |
| **Largest Contentful Paint (LCP)** | **6,496 ms** | **206 ms** (~300 ms prod) | **13,286 ms** | **751 ms** (~850 ms prod) | **~15–17× faster** |
| **Speed Index** | 5,297 ms | 392 ms | **16,431 ms** | **751 ms** | **~21× faster** |
| **Time to Interactive (TTI)** | 9,320 ms | 206 ms | **38,605 ms** | **751 ms** | **~51× faster** |
| **Total Blocking Time (TBT)** | 123 ms | **0 ms** | **953 ms** | **0 ms** | **-100%** |
| **Cumulative Layout Shift (CLS)** | 0.097 | **0.000** | **0.209** (fails CWV) | **0.000** | **-100%** |
| **JavaScript Shipped (Decoded)** | **9,855 KB** (251 files) | **39 KB** (2 files) | **9,855 KB** (251 files) | **39 KB** (2 files) | **-99.6%** |
| **JavaScript Transferred** | 3,008 KB | **16 KB** | 3,007 KB | **16 KB** | **-99.5%** |
| **Total HTTP Requests** | **446** | **68** | **430** | **59** | **-86%** |
| **Third-Party Domains** | **41** | **3** (localhost + 2 media CDNs) | **41** | **3** | **-93%** |
| **Web Fonts Downloaded** | 496 KB (4 `.ttf`) | **0 KB** (system UI stack) | 496 KB (4 `.ttf`) | **0 KB** | **-100%** |
| **Total Page Transfer** | 6,783 KB | **1,596 KB** *(98% TV Azteca CDN imgs)* | 6,325 KB | **1,217 KB** | **-81%** |

### Live EPG Guide (`/epg`) — Live `envivo.tvazteca.com/epg` vs. Go + Datastar Re-Architecture

| Metric | Live Desktop | Rebuilt Desktop | Live Mobile 4G | Rebuilt Mobile 4G | Improvement (Mobile 4G) |
| :--- | ---: | ---: | ---: | ---: | :--- |
| **Lighthouse Scores (P/A/BP/S)** | 70 / 88 / 77 / 100 | **100 / 100 / 100 / 100** | **54** / 92 / 77 / 100 | **100 / 100 / 100 / 100** | **+46 Perf pts** |
| **LCP** | 4,373 ms | **204 ms** (~300 ms prod) | **15,764 ms** | **753 ms** (~850 ms prod) | **~18–20× faster** |
| **Time to Interactive (TTI)** | 4,377 ms | **204 ms** | **18,159 ms** | **753 ms** | **~24× faster** |
| **Total Blocking Time (TBT)** | 8 ms | **0 ms** | **447 ms** | **0 ms** | **-100%** |
| **JavaScript Shipped (Decoded)** | **5,140 KB** (102 files) | **39 KB** (2 files) | **5,140 KB** (102 files) | **39 KB** (2 files) | **-99.2%** |
| **Total HTTP Requests / Domains** | 194 reqs / 25 domains | **24 reqs / 2 domains** | 192 reqs / 25 domains | **24 reqs / 2 domains** | **-88% reqs / -92% domains** |

---

## 2. Root-Cause Diagnosis: Why Live `envivo.tvazteca.com` Is Slow

1. **Empty 1.8 KB SPA Shell + Massive Webpack Chunk Waterfall (450 chunks, 251 JS files loaded):**
   - `GET https://envivo.tvazteca.com/` returns an empty `<div id="root"></div>` (`1,879` bytes) from S3/CloudFront with `x-cache: Error from cloudfront`.
   - The browser cannot render a single channel or program until it downloads, parses, and executes **`9.85 MB` of decoded JavaScript across 251 script files** (`3.0 MB` over the wire), burning **`953 ms` of main-thread TBT** on mobile and pushing **TTI to 38.6 seconds**.
2. **Sequential Client-Side API Waterfall + 10 CORS Preflights:**
   - On every visit, the browser must execute a multi-stage waterfall:
     1. `GET next.platform.mediastre.am/ott?domain=envivo.tvazteca.com`
     2. `GET next-apps.mdstrm.com/web/.../release.json`
     3. Firebase `signupNewUser` + `getAccountInfo` anonymous auth roundtrips
     4. **10 `OPTIONS` CORS preflights + 15+ separate `POST next.mediastream.co/graphql` requests** (up to `219 KB` each)
     5. Eager Google IMA Ad SDK iframes (`imasdk.googleapis.com`) + Mediastream Lightning Player bootstrap before the user even interacts.
3. **41 Domains & 17 Third-Party Cookies:**
   - AppsFlyer (`wa.appsflyersdk.com`), OneLink (`wa.onelink.me`), Mediarithmics (`events.mediarithmics.com`), Google IMA, DoubleClick, Firebase, and Mediastream federation iframes fire immediately on page load, dragging Best Practices down to **73 / 100**.
4. **Font & Header Configuration Bugs:**
   - The `<head>` inline CSS loads **uncompressed `.ttf` fonts (`496 KB`)** instead of `.woff2`, and contains invalid CSS (`font-weight: medium` instead of `500`).
   - Production CSP headers still expose `http://localhost:9009`, `http://localhost:*`, `'unsafe-inline'`, and `'unsafe-eval'`.
5. **Unoptimized Channel Logos on CDN:**
   - Several tiny `44×44 px` channel logos on `platform-static.cdn.mdstrm.com` are served as heavy PNGs (`73 KB` to `184 KB` each — totaling `~1.3 MB` on `/epg` alone!).

---

## 3. Accessibility (WCAG 2.1 AA) & Android TV 10-Foot Readiness Audit

| Defect / TV Ergonomics Check | Live Home (`/`) | Live EPG (`/epg`) | Go + Datastar Re-Architecture |
| :--- | :--- | :--- | :--- |
| **Color contrast (`color-contrast`)** | **Fails** | Passes | **100% Pass** (OKLCH high-contrast tokens) |
| **Heading hierarchy (`heading-order` / `h1`)** | **Fails** (mobile) | **0 headings (`h1Count: 0`)** | **100% Pass** (strict `h1 → h2 → h3`) |
| **Semantic lists (`list` / `listitem`)** | **Fails** | **Fails** | **100% Pass** |
| **WCAG 2.5.8 target size (`< 24 px`)** | **38 small targets (Fails)** | **26 small targets (Fails)** | **0** (all controls `≥ 44×44 px`) |
| **Android TV 10-ft focus targets (`< 44 px`)** | **69 undersized targets** | **26 undersized targets** | **0** (all controls `≥ 44–52 px`) |
| **Skip-to-content link (WCAG 2.4.1)** | Missing | Missing | **Implemented** |
| **2D D-Pad Spatial Navigation & Channel Zap** | None | None | **Full D-pad + `PgUp/PgDn` channel zap** |
| **10-Foot TV Overscan Safe Area & Focus Halo** | None | None | **Built-in `Modo TV 10ft` (`T` key / auto-UA)** |
| **Page Title Quality** | `Home \| TV Azteca En Vivo` | `Epg Page \| TV Azteca En Vivo` | Clean localized Spanish titles |
| **Console Errors & 3rd-Party Cookies** | Fails (17 cookies + console errors) | Fails (13 cookies) | **0 console errors, 0 third-party cookies** |

---

## 4. Two-Track Stakeholder Roadmap

### Track 1 — Immediate Quick Wins on Current `envivo.tvazteca.com` (1–2 Weeks)
Even before a full platform migration, the current team can immediately recover **~25–35 Lighthouse points**:
1. **Defer Player & Google IMA SDK until user intent (or after LCP):** Eliminates eager ad-SDK iframes and cuts initial JS execution by > 40%.
2. **Replace `.ttf` fonts with subset `.woff2` & fix `font-weight: 500`:** Saves `~400 KB` and fixes medium weight rendering.
3. **Re-export the 19 channel PNG logos to WebP/SVG (`< 5 KB` each):** Cuts `~1.1 MB` off every Home & EPG visit.
4. **Fix `/epg` accessibility quick wins:** Add an `<h1>` heading, fix invalid `<ul>/<li>` markup, raise touch/remote target sizes to `≥ 44 px`, and clean dev `localhost` rules out of the production CSP header.
5. **Audit overlapping trackers:** Defer AppsFlyer/Mediarithmics beacons until `requestIdleCallback`.

### Track 2 — Strategic Re-Architecture: Shared Go + Datastar Web & Android TV Platform
Our working prototype proves that a single lightweight **Go Backend-for-Frontend (BFF)** solves **both Web and Android TV** simultaneously:
1. **Single Cached Backend Aggregation:** Collapses 15+ sequential browser GraphQL calls + 10 CORS preflights into **1 parallel server fan-out** cached with TTL + `singleflight` (`1–3 ms` local, `~60–100 ms` on edge CDN).
2. **Zero-Bloat SSR + Datastar SSE (`39 KB` JS total vs. `9,855 KB`):** Delivers **100 / 100 / 100 / 100** on Desktop and Mobile 4G with `0 ms` TBT and `0.000` CLS while keeping live EPG filtering, channel switching, program `<dialog>` modals, season tabs, and live search completely interactive.
3. **Direct Adaptive HLS Playback (`.m3u8`):** Both live linear/FAST channels (`https://mdstrm.com/live-stream-playlist/{id}.m3u8`) and VOD episodes (`https://mdstrm.com/video/{mediaId}.m3u8`) stream natively in Safari, via on-demand `hls.js` on desktop browsers, and directly in **Android TV Media3 / ExoPlayer**.
4. **Zero-Rewrite Path to Native Android TV:** See [ANDROID_TV_ARCHITECTURE.md](../docs/ANDROID_TV_ARCHITECTURE.md) — Phase 1 launches immediately with the built-in **10-Foot Leanback Mode** (PWA/TWA), while Phase 2 connects a native **Jetpack Compose for TV + ExoPlayer** app to the exact same `/api/v1/tv/home`, `/api/v1/tv/epg`, and `/api/v1/tv/shows/{slug}` endpoints already running in this server.
