// TV Azteca En Vivo — Android TV 10-Foot D-Pad Controller & Lazy HLS Player (~3 KB)
(() => {
  const TV_KEY = 'azteca_tv_mode';

  function applyTVMode(on) {
    document.documentElement.dataset.tvMode = on ? 'on' : 'off';
    const btn = document.getElementById('tv-mode-btn');
    if (btn) btn.setAttribute('aria-pressed', on ? 'true' : 'false');
    try { localStorage.setItem(TV_KEY, on ? '1' : '0'); } catch {}
  }

  // Restore TV mode preference (or auto-detect Android TV User-Agent)
  const isAndroidTV = /AndroidTV|AFT|BRAVIA|SmartTV|Leanback|GoogleTV/i.test(navigator.userAgent);
  let savedTV = false;
  try { savedTV = localStorage.getItem(TV_KEY) === '1'; } catch {}
  if (isAndroidTV || savedTV) applyTVMode(true);

  window.toggleTVMode = () => {
    applyTVMode(document.documentElement.dataset.tvMode !== 'on');
  };

  // Spatial D-Pad Navigation for Android TV / Leanback & Keyboard Users
  const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex="0"]';

  function getVisibleFocusables(root) {
    return [...root.querySelectorAll(FOCUSABLE)].filter(el => {
      const r = el.getBoundingClientRect();
      return r.width > 0 && r.height > 0 && getComputedStyle(el).visibility !== 'hidden';
    });
  }

  function moveSpatial(dir) {
    const dialog = document.querySelector('dialog[open]');
    const scope = dialog || document;
    const items = getVisibleFocusables(scope);
    if (!items.length) return;

    const current = document.activeElement;
    if (!current || !scope.contains(current) || current === document.body) {
      items[0].focus({ preventScroll: false });
      return;
    }

    const cr = current.getBoundingClientRect();
    const cx = cr.left + cr.width / 2;
    const cy = cr.top + cr.height / 2;

    let best = null;
    let bestScore = Infinity;

    for (const el of items) {
      if (el === current) continue;
      const r = el.getBoundingClientRect();
      const ex = r.left + r.width / 2;
      const ey = r.top + r.height / 2;
      const dx = ex - cx;
      const dy = ey - cy;

      if (dir === 'ArrowRight' && dx <= 8) continue;
      if (dir === 'ArrowLeft' && dx >= -8) continue;
      if (dir === 'ArrowDown' && dy <= 8) continue;
      if (dir === 'ArrowUp' && dy >= -8) continue;

      const primary = (dir === 'ArrowLeft' || dir === 'ArrowRight') ? Math.abs(dx) : Math.abs(dy);
      const secondary = (dir === 'ArrowLeft' || dir === 'ArrowRight') ? Math.abs(dy) : Math.abs(dx);
      const score = primary + secondary * 2.8;
      if (score < bestScore) {
        bestScore = score;
        best = el;
      }
    }

    if (best) {
      best.focus({ preventScroll: false });
      best.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'smooth' });
    }
  }

  function zapChannel(delta) {
    const pills = [...document.querySelectorAll('.channel-pill[data-channel-id]')];
    if (!pills.length) return;
    let idx = pills.findIndex(p => p.getAttribute('aria-pressed') === 'true');
    if (idx < 0) idx = 0;
    const next = pills[(idx + delta + pills.length) % pills.length];
    if (next) {
      next.focus();
      next.click();
    }
  }

  document.addEventListener('keydown', e => {
    const tag = document.activeElement?.tagName;
    const isTyping = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';

    if (e.key === 'Escape') {
      const dlg = document.querySelector('dialog[open]');
      if (dlg) {
        dlg.close();
        e.preventDefault();
      }
      return;
    }

    if (isTyping) return;

    if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
      if (document.documentElement.dataset.tvMode === 'on' || document.activeElement?.closest('.rail-track, .epg-grid, .card-grid')) {
        e.preventDefault();
        moveSpatial(e.key);
      }
      return;
    }

    if (e.key === 'PageUp' || e.key === 'ChannelUp') {
      e.preventDefault();
      zapChannel(-1);
    } else if (e.key === 'PageDown' || e.key === 'ChannelDown') {
      e.preventDefault();
      zapChannel(1);
    } else if (e.key === 't' || e.key === 'T') {
      e.preventDefault();
      window.toggleTVMode();
    } else if (e.key === 'g' || e.key === 'G') {
      if (location.pathname !== '/epg') location.href = '/epg';
    } else if (e.key === '/') {
      e.preventDefault();
      const input = document.querySelector('input[type="search"]');
      if (input) input.focus();
      else location.href = '/buscar';
    } else if (e.key === 'm' || e.key === 'M') {
      const v = document.querySelector('video');
      if (v) v.muted = !v.muted;
    } else if (e.key === 'f' || e.key === 'F') {
      const v = document.querySelector('video, .player-frame');
      if (v && v.requestFullscreen) v.requestFullscreen().catch(() => {});
    }
  });

  // On-Demand HLS Player Mounter (Zero scripts loaded until user presses Play!)
  let hlsPromise = null;
  function loadHlsJs() {
    if (window.Hls) return Promise.resolve(window.Hls);
    if (!hlsPromise) {
      hlsPromise = new Promise((resolve, reject) => {
        const s = document.createElement('script');
        s.src = 'https://cdn.jsdelivr.net/npm/hls.js@1.5.18/dist/hls.min.js';
        s.onload = () => resolve(window.Hls);
        s.onerror = reject;
        document.head.appendChild(s);
      });
    }
    return hlsPromise;
  }

  window.mountHlsPlayer = async (videoId, hlsUrl, embedFallback) => {
    const video = document.getElementById(videoId);
    if (!video || !hlsUrl) return;

    if (video.canPlayType('application/vnd.apple.mpegurl')) {
      video.src = hlsUrl;
      video.play().catch(() => {});
      return;
    }

    try {
      const Hls = await loadHlsJs();
      if (Hls && Hls.isSupported()) {
        if (video._hls) video._hls.destroy();
        const hls = new Hls({ lowLatencyMode: true, maxBufferLength: 20 });
        hls.loadSource(hlsUrl);
        hls.attachMedia(video);
        hls.on(Hls.Events.MANIFEST_PARSED, () => video.play().catch(() => {}));
        hls.on(Hls.Events.ERROR, (_, data) => {
          if (data.fatal && embedFallback && video.parentElement) {
            hls.destroy();
            const iframe = document.createElement('iframe');
            iframe.className = 'player-iframe';
            iframe.src = embedFallback;
            iframe.allow = 'autoplay; fullscreen; encrypted-media';
            iframe.allowFullscreen = true;
            iframe.title = 'Reproductor TV Azteca En Vivo';
            video.replaceWith(iframe);
          }
        });
        video._hls = hls;
        return;
      }
    } catch {}

    if (embedFallback && video.parentElement) {
      const iframe = document.createElement('iframe');
      iframe.className = 'player-iframe';
      iframe.src = embedFallback;
      iframe.allow = 'autoplay; fullscreen; encrypted-media';
      iframe.allowFullscreen = true;
      iframe.title = 'Reproductor TV Azteca En Vivo';
      video.replaceWith(iframe);
    }
  };
})();
