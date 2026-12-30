package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/epg"
	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/upstream"
	"github.com/starfederation/datastar-go/datastar"
)

type PageData struct {
	Title           string
	Description     string
	ActiveNav       string
	Page            string
	ActiveChannelID string
	Stage           StageView
	ChannelStrip    ChannelStripView
	Highlights      []upstream.Episode
	Rails           []upstream.Category
	NavCategories   []upstream.Category
	Category        *upstream.Category
	Detail          *upstream.ShowDetail
	Timeline        epg.TimelineView
	EPGView         EPGGridView
	Search          SearchView
	ErrView         ErrorView
}

type StageView struct {
	Channel       upstream.LiveChannel
	NowPlaying    *epg.WindowSlot
	NextUp        *epg.WindowSlot
	TotalChannels int
	Playing       bool
}

type ChannelStripView struct {
	Rows            []epg.ChannelRow
	ActiveChannelID string
}

type EPGGridView struct {
	Timeline        epg.TimelineView
	ActiveChannelID string
}

type ProgramDialogView struct {
	Channel upstream.LiveChannel
	Slot    epg.WindowSlot
}

type VODDialogView struct {
	Title     string
	ShowTitle string
	MediaID   string
	HLSURL    string
	EmbedURL  string
}

type SearchView struct {
	Query    string
	Channels []upstream.LiveChannel
	Programs []epg.WindowSlot
	Shows    []upstream.Show
}

type ErrorView struct {
	Message     string
	UpstreamURL string
	StatusCode  int
	WAFBlocked  bool
}

func isForceRefresh(r *http.Request) bool {
	return r.URL.Query().Get("refresh") == "1"
}

func makeErrorView(err error) ErrorView {
	ev := ErrorView{Message: err.Error()}
	var ue *upstream.UpstreamError
	if errors.As(err, &ue) {
		ev.UpstreamURL = ue.URL
		ev.StatusCode = ue.StatusCode
		ev.WAFBlocked = ue.WAFBlocked
		ev.Message = ue.Message
	}
	return ev
}

func (s *Server) renderUpstreamErrorPage(w http.ResponseWriter, err error) {
	s.writeHTML(w, http.StatusBadGateway, PageData{
		Title:       "Error de upstream",
		Description: "Diagnóstico de conexión en tiempo real con TV Azteca En Vivo.",
		Page:        "error",
		ErrView:     makeErrorView(err),
	})
}

func buildStageView(tl epg.TimelineView, channelID string, playing bool) StageView {
	if len(tl.Rows) == 0 {
		return StageView{TotalChannels: tl.TotalChannels, Playing: playing}
	}
	chosen := tl.Rows[0]
	for _, r := range tl.Rows {
		if r.Channel.ID == channelID {
			chosen = r
			break
		}
	}
	return StageView{
		Channel:       chosen.Channel,
		NowPlaying:    chosen.NowPlaying,
		NextUp:        chosen.NextUp,
		TotalChannels: tl.TotalChannels,
		Playing:       playing,
	}
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	home, err := s.upstream.GetHomeData(r.Context(), isForceRefresh(r))
	if err != nil {
		s.renderUpstreamErrorPage(w, err)
		return
	}

	tl := epg.BuildWindow(home.Channels, time.Now(), "hoy", 0, "")
	activeID := r.URL.Query().Get("channel")
	if activeID == "" && len(tl.Rows) > 0 {
		activeID = tl.Rows[0].Channel.ID
	}

	s.writeHTML(w, http.StatusOK, PageData{
		Title:           "Inicio",
		Description:     "Disfruta canales de TV Azteca en vivo gratis, guía EPG 24h y programas bajo demanda — optimizado para Web y Android TV.",
		ActiveNav:       "home",
		Page:            "home",
		ActiveChannelID: activeID,
		Stage:           buildStageView(tl, activeID, false),
		ChannelStrip: ChannelStripView{
			Rows:            tl.Rows,
			ActiveChannelID: activeID,
		},
		Highlights: home.HighlightEpisodes,
		Rails:      home.Rails,
	})
}

func (s *Server) handleEPG(w http.ResponseWriter, r *http.Request) {
	channels, err := s.upstream.GetLiveEPG(r.Context(), isForceRefresh(r))
	if err != nil {
		s.renderUpstreamErrorPage(w, err)
		return
	}

	day := r.URL.Query().Get("day")
	if day != "manana" {
		day = "hoy"
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	tl := epg.BuildWindow(channels, time.Now(), day, 0, q)
	activeID := r.URL.Query().Get("channel")
	if activeID == "" && len(tl.Rows) > 0 {
		activeID = tl.Rows[0].Channel.ID
	}

	s.writeHTML(w, http.StatusOK, PageData{
		Title:           "Guía de Programación En Vivo",
		Description:     "Consulta la programación en vivo de los 19 canales de TV Azteca en tiempo real con reproducción directa HLS y soporte Android TV.",
		ActiveNav:       "epg",
		Page:            "epg",
		ActiveChannelID: activeID,
		Stage:           buildStageView(tl, activeID, false),
		Timeline:        tl,
		EPGView: EPGGridView{
			Timeline:        tl,
			ActiveChannelID: activeID,
		},
	})
}

func (s *Server) handleSecciones(w http.ResponseWriter, r *http.Request) {
	home, err := s.upstream.GetHomeData(r.Context(), isForceRefresh(r))
	if err != nil {
		s.renderUpstreamErrorPage(w, err)
		return
	}
	s.writeHTML(w, http.StatusOK, PageData{
		Title:         "Secciones",
		Description:   "Explora todas las categorías de TV Azteca En Vivo: deportes, novelas, noticias, microdramas, comedia y podcasts.",
		ActiveNav:     "secciones",
		Page:          "secciones",
		NavCategories: home.NavCategories,
	})
}

func (s *Server) handleCategoria(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	cat, err := s.upstream.GetCategoryBySlug(r.Context(), slug, isForceRefresh(r))
	if err != nil {
		s.renderUpstreamErrorPage(w, err)
		return
	}
	s.writeHTML(w, http.StatusOK, PageData{
		Title:       cat.Name,
		Description: fmt.Sprintf("Programas y episodios de %s gratis en TV Azteca En Vivo.", cat.Name),
		ActiveNav:   "secciones",
		Page:        "categoria",
		Category:    cat,
	})
}

func (s *Server) handleShow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	detail, err := s.upstream.GetShowDetail(r.Context(), slug, "", 1, isForceRefresh(r))
	if err != nil {
		s.renderUpstreamErrorPage(w, err)
		return
	}
	desc := detail.Show.ShortDescription
	if desc == "" {
		desc = detail.Show.Description
	}
	if desc == "" {
		desc = fmt.Sprintf("Mira episodios completos de %s gratis en TV Azteca En Vivo.", detail.Show.Title)
	}
	s.writeHTML(w, http.StatusOK, PageData{
		Title:       detail.Show.Title,
		Description: desc,
		ActiveNav:   "secciones",
		Page:        "show",
		Detail:      detail,
	})
}

func (s *Server) handleBuscar(w http.ResponseWriter, r *http.Request) {
	home, err := s.upstream.GetHomeData(r.Context(), isForceRefresh(r))
	if err != nil {
		s.renderUpstreamErrorPage(w, err)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	res := filterSearch(home, q)
	s.writeHTML(w, http.StatusOK, PageData{
		Title:       "Buscar",
		Description: "Busca canales en vivo, horarios EPG y programas bajo demanda de TV Azteca En Vivo.",
		ActiveNav:   "buscar",
		Page:        "buscar",
		Search:      res,
	})
}

// --- Datastar SSE Handlers ---

func (s *Server) handleSSEChannel(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	channels, err := s.upstream.GetLiveEPG(r.Context(), false)
	if err != nil {
		s.sendSSEError(w, r, err)
		return
	}
	tl := epg.BuildWindow(channels, time.Now(), "hoy", 0, "")
	stage := buildStageView(tl, channelID, false)

	stageHTML, err := s.renderTemplate("live_stage", stage)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(stageHTML)
	_ = sse.MarshalAndPatchSignals(map[string]any{"activeChannel": stage.Channel.ID})
	// Update active state on channel strip pills without re-sending entire strip
	_ = sse.ExecuteScript(fmt.Sprintf(`document.querySelectorAll('.channel-pill[data-channel-id], .epg-channel-btn').forEach(el => {
		const id = el.dataset.channelId || '';
		if (id) {
			const on = id === %q;
			el.setAttribute('aria-pressed', on ? 'true' : 'false');
			el.classList.toggle('is-active', on);
		}
	});`, stage.Channel.ID))
}

func (s *Server) handleSSEPlayLive(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	channels, err := s.upstream.GetLiveEPG(r.Context(), false)
	if err != nil {
		s.sendSSEError(w, r, err)
		return
	}
	tl := epg.BuildWindow(channels, time.Now(), "hoy", 0, "")
	stage := buildStageView(tl, channelID, true)

	// Fetch a fresh per-session access_token for linear channels (prevents 401 Invalid Token).
	hlsURL := stage.Channel.HLSURL
	embedURL := stage.Channel.EmbedURL
	if auth, authErr := s.upstream.GetLiveStreamAuth(r.Context(), stage.Channel.ID); authErr == nil && auth != nil {
		hlsURL = auth.HLSURL
		embedURL = auth.EmbedURL
		stage.Channel.HLSURL = hlsURL
		stage.Channel.EmbedURL = embedURL
	}

	stageHTML, err := s.renderTemplate("live_stage", stage)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(stageHTML)
	_ = sse.ExecuteScript(fmt.Sprintf(`window.mountHlsPlayer('live-video-el', %q, %q);`, hlsURL, embedURL))
}

func (s *Server) handleSSEPlayVOD(w http.ResponseWriter, r *http.Request) {
	mediaID := r.PathValue("mediaId")
	title := strings.TrimSpace(r.URL.Query().Get("title"))
	showTitle := strings.TrimSpace(r.URL.Query().Get("show"))
	if title == "" {
		title = "Episodio TV Azteca"
	}
	rc, err := s.upstream.GetReleaseConfig(r.Context(), false)
	playerID := "6850729b0764e30e5c472581"
	if err == nil && rc.PlayerVodID != "" {
		playerID = rc.PlayerVodID
	}

	view := VODDialogView{
		Title:     title,
		ShowTitle: showTitle,
		MediaID:   mediaID,
		HLSURL:    fmt.Sprintf("https://mdstrm.com/video/%s.m3u8", mediaID),
		EmbedURL:  fmt.Sprintf("https://mdstrm.com/embed/%s?player=%s&autoplay=true", mediaID, playerID),
	}

	frag, err := s.renderTemplate("vod_dialog", view)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(frag)
	_ = sse.ExecuteScript(fmt.Sprintf(`const d = document.getElementById('detail-dialog'); if (d && !d.open) d.showModal(); window.mountHlsPlayer('vod-video-el', %q, %q);`, view.HLSURL, view.EmbedURL))
}

func (s *Server) handleSSEEPG(w http.ResponseWriter, r *http.Request) {
	type signals struct {
		DayMode       string `json:"dayMode"`
		OffsetHours   int    `json:"offsetHours"`
		EPGQuery      string `json:"epgQuery"`
		ActiveChannel string `json:"activeChannel"`
	}
	sig := &signals{DayMode: "hoy"}
	_ = datastar.ReadSignals(r, sig)

	channels, err := s.upstream.GetLiveEPG(r.Context(), false)
	if err != nil {
		s.sendSSEError(w, r, err)
		return
	}

	tl := epg.BuildWindow(channels, time.Now(), sig.DayMode, sig.OffsetHours, sig.EPGQuery)
	frag, err := s.renderTemplate("epg_grid", EPGGridView{
		Timeline:        tl,
		ActiveChannelID: sig.ActiveChannel,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(frag)
}

func (s *Server) handleSSEProgram(w http.ResponseWriter, r *http.Request) {
	liveID := r.PathValue("liveId")
	schedID := r.PathValue("schedId")
	channels, err := s.upstream.GetLiveEPG(r.Context(), false)
	if err != nil {
		s.sendSSEError(w, r, err)
		return
	}

	tl := epg.BuildWindow(channels, time.Now(), "hoy", 0, "")
	var foundCh upstream.LiveChannel
	var foundSlot epg.WindowSlot
	matched := false

	for _, ch := range channels {
		if ch.ID != liveID {
			continue
		}
		foundCh = ch
		for _, sc := range ch.Schedules {
			if sc.ID == schedID {
				start := sc.DateStart.In(epg.MexicoCityLoc)
				end := sc.DateEnd.In(epg.MexicoCityLoc)
				foundSlot = epg.WindowSlot{
					ID:           sc.ID,
					ChannelID:    ch.ID,
					ChannelName:  ch.Name,
					Name:         sc.Name,
					Description:  sc.Description,
					TimeLabel:    fmt.Sprintf("%s – %s", epg.FormatClockES(start), epg.FormatClockES(end)),
					DurationText: epg.FormatDurationES(end.Sub(start)),
					IsLive:       sc.Current,
				}
				matched = true
				break
			}
		}
	}
	if !matched {
		for _, row := range tl.Rows {
			if row.Channel.ID == liveID && row.NowPlaying != nil {
				foundCh = row.Channel
				foundSlot = *row.NowPlaying
				matched = true
				break
			}
		}
	}
	if !matched && len(tl.Rows) > 0 && tl.Rows[0].NowPlaying != nil {
		foundCh = tl.Rows[0].Channel
		foundSlot = *tl.Rows[0].NowPlaying
	}

	frag, err := s.renderTemplate("program_dialog", ProgramDialogView{
		Channel: foundCh,
		Slot:    foundSlot,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(frag)
	_ = sse.ExecuteScript(`const d = document.getElementById('detail-dialog'); if (d && !d.open) d.showModal();`)
}

func (s *Server) handleSSESeason(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	seasonID := r.PathValue("seasonId")
	detail, err := s.upstream.GetShowDetail(r.Context(), slug, seasonID, 1, false)
	if err != nil {
		s.sendSSEError(w, r, err)
		return
	}
	frag, err := s.renderTemplate("season_episodes", detail)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(frag)
}

func (s *Server) handleSSESearch(w http.ResponseWriter, r *http.Request) {
	type signals struct {
		SearchQuery string `json:"searchQuery"`
	}
	sig := &signals{}
	_ = datastar.ReadSignals(r, sig)

	home, err := s.upstream.GetHomeData(r.Context(), false)
	if err != nil {
		s.sendSSEError(w, r, err)
		return
	}
	res := filterSearch(home, sig.SearchQuery)
	frag, err := s.renderTemplate("search_results", res)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(frag)
}

func (s *Server) sendSSEError(w http.ResponseWriter, r *http.Request, err error) {
	frag, tplErr := s.renderTemplate("upstream_error", makeErrorView(err))
	if tplErr != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	_ = sse.PatchElements(fmt.Sprintf(`<div id="detail-dialog-content" class="dialog-shell"><div class="dialog-body">%s</div></div>`, frag))
	_ = sse.ExecuteScript(`const d = document.getElementById('detail-dialog'); if (d && !d.open) d.showModal();`)
}

func filterSearch(home *upstream.HomeData, rawQuery string) SearchView {
	q := strings.TrimSpace(rawQuery)
	out := SearchView{Query: q}
	if q == "" {
		return out
	}
	ql := strings.ToLower(q)

	for _, ch := range home.Channels {
		if strings.Contains(strings.ToLower(ch.Name), ql) {
			out.Channels = append(out.Channels, ch)
		}
		for _, sc := range ch.Schedules {
			if len(out.Programs) >= 12 {
				break
			}
			if strings.Contains(strings.ToLower(sc.Name), ql) || strings.Contains(strings.ToLower(sc.Description), ql) {
				start := sc.DateStart.In(epg.MexicoCityLoc)
				end := sc.DateEnd.In(epg.MexicoCityLoc)
				out.Programs = append(out.Programs, epg.WindowSlot{
					ID:          sc.ID,
					ChannelID:   ch.ID,
					ChannelName: ch.Name,
					Name:        sc.Name,
					TimeLabel:   fmt.Sprintf("%s – %s", epg.FormatClockES(start), epg.FormatClockES(end)),
					IsLive:      sc.Current,
				})
			}
		}
	}

	seenShows := make(map[string]bool)
	for _, rail := range home.Rails {
		for _, sh := range rail.Shows {
			if seenShows[sh.ID] {
				continue
			}
			if strings.Contains(strings.ToLower(sh.Title), ql) ||
				strings.Contains(strings.ToLower(sh.Description), ql) ||
				strings.Contains(strings.ToLower(rail.Name), ql) {
				seenShows[sh.ID] = true
				out.Shows = append(out.Shows, sh)
			}
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
