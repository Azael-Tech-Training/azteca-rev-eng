package web

import (
	"net/http"
	"time"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/epg"
)

// handleAPITVHome provides a single aggregated JSON payload for an Android TV (Compose for TV / ExoPlayer) client.
// Replaces 15+ sequential GraphQL calls and 10 CORS preflights with one cached < 15 ms BFF response.
func (s *Server) handleAPITVHome(w http.ResponseWriter, r *http.Request) {
	home, err := s.upstream.GetHomeData(r.Context(), isForceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, makeErrorView(err))
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, home)
}

// handleAPITVEPG returns the windowed 19-channel EPG + direct HLS playlist URLs ready for Media3/ExoPlayer.
func (s *Server) handleAPITVEPG(w http.ResponseWriter, r *http.Request) {
	channels, err := s.upstream.GetLiveEPG(r.Context(), isForceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, makeErrorView(err))
		return
	}
	day := r.URL.Query().Get("day")
	q := r.URL.Query().Get("q")
	tl := epg.BuildWindow(channels, time.Now(), day, 0, q)
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, tl)
}

// handleAPITVLiveStream returns a fresh, signed HLS URL (with access_token) for ExoPlayer/Media3 live playback.
func (s *Server) handleAPITVLiveStream(w http.ResponseWriter, r *http.Request) {
	liveID := r.PathValue("id")
	auth, err := s.upstream.GetLiveStreamAuth(r.Context(), liveID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, makeErrorView(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, auth)
}

// handleAPITVShow returns full show metadata, seasons, and episodes with direct VOD HLS URLs.
func (s *Server) handleAPITVShow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	seasonID := r.URL.Query().Get("season")
	detail, err := s.upstream.GetShowDetail(r.Context(), slug, seasonID, 1, isForceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, makeErrorView(err))
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=120")
	writeJSON(w, http.StatusOK, detail)
}

// handleAPITVManifest describes the shared BFF capabilities for Android TV native/TWA clients.
func (s *Server) handleAPITVManifest(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"appName":       "TV Azteca En Vivo",
		"androidTvMode": "leanback-10ft",
		"playerEngine":  "Media3 / ExoPlayer HLS (direct .m3u8) + Web fallback",
		"endpoints": map[string]string{
			"home":       "/api/v1/tv/home",
			"epg":        "/api/v1/tv/epg",
			"liveStream": "/api/v1/tv/live/{id}/stream",
			"show":       "/api/v1/tv/shows/{slug}",
		},
		"dpadShortcuts": []string{
			"ArrowKeys: Spatial 2D navigation",
			"Enter/DPAD_CENTER: Play live or VOD HLS",
			"ChannelUp/ChannelDown (PgUp/PgDn): Instant channel zapping",
			"G: Live EPG Guide",
			"Escape/Back: Close modal or return",
		},
	})
}
