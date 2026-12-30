package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	DefaultBootstrapURL = "https://next.platform.mediastre.am/ott?domain=envivo.tvazteca.com"
	DefaultEmbedHost    = "https://mdstrm.com"
	DefaultEPGTTL       = 2 * time.Minute
	DefaultCatalogTTL   = 10 * time.Minute
)

// UpstreamError describes a live HTTP upstream failure or WAF/anti-bot block.
type UpstreamError struct {
	URL        string
	StatusCode int
	Location   string
	WAFBlocked bool
	Message    string
	Err        error
}

func (e *UpstreamError) Error() string {
	if e.WAFBlocked {
		return fmt.Sprintf("upstream WAF/anti-bot redirect on %s (HTTP %d -> %s): %s", e.URL, e.StatusCode, e.Location, e.Message)
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("upstream HTTP %d on %s: %s", e.StatusCode, e.URL, e.Message)
	}
	return fmt.Sprintf("upstream request failed on %s: %s", e.URL, e.Message)
}

func (e *UpstreamError) Unwrap() error { return e.Err }

// Config controls the real-time HTTP upstream client.
type Config struct {
	BootstrapURL string
	GraphQLURL   string
	ClientID     string
	AuthHeader   string
	EmbedHost    string
	EPGTTL       time.Duration
	CatalogTTL   time.Duration
	HTTPClient   *http.Client
}

// ConfigFromEnv builds Config from environment variables with sane production defaults.
func ConfigFromEnv() Config {
	cfg := Config{
		BootstrapURL: envOr("AZTECA_OTT_BOOTSTRAP_URL", DefaultBootstrapURL),
		GraphQLURL:   os.Getenv("AZTECA_GRAPHQL_URL"),
		ClientID:     os.Getenv("AZTECA_CLIENT_ID"),
		AuthHeader:   os.Getenv("UPSTREAM_AUTH_HEADER"),
		EmbedHost:    envOr("AZTECA_EMBED_HOST", DefaultEmbedHost),
		EPGTTL:       DefaultEPGTTL,
		CatalogTTL:   DefaultCatalogTTL,
	}
	if raw := os.Getenv("AZTECA_CACHE_TTL"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			cfg.EPGTTL = d
			cfg.CatalogTTL = d * 3
		}
	}
	return cfg
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

type cacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

// Client fetches TV Azteca En Vivo catalog, live channels, EPG, and shows in real time over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	sf   singleflight.Group

	mu           sync.RWMutex
	releaseCache *cacheEntry[*ReleaseConfig]
	epgCache     *cacheEntry[[]LiveChannel]
	homeCache    *cacheEntry[*HomeData]
	catCache     map[string]*cacheEntry[*Category]
	showCache    map[string]*cacheEntry[*ShowDetail]
}

// NewClient constructs a real-time HTTP upstream client that detects redirects/WAF gates without bypassing them.
func NewClient(cfg Config) *Client {
	if cfg.BootstrapURL == "" {
		cfg.BootstrapURL = DefaultBootstrapURL
	}
	if cfg.EmbedHost == "" {
		cfg.EmbedHost = DefaultEmbedHost
	}
	if cfg.EPGTTL <= 0 {
		cfg.EPGTTL = DefaultEPGTTL
	}
	if cfg.CatalogTTL <= 0 {
		cfg.CatalogTTL = DefaultCatalogTTL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{
			Timeout: 12 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Client{
		cfg:       cfg,
		http:      hc,
		catCache:  make(map[string]*cacheEntry[*Category]),
		showCache: make(map[string]*cacheEntry[*ShowDetail]),
	}
}

func (c *Client) doRequest(ctx context.Context, method, targetURL string, body []byte, headers map[string]string) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, rdr)
	if err != nil {
		return nil, &UpstreamError{URL: targetURL, Message: err.Error(), Err: err}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AztecaTV-BFF/1.0 (+https://envivo.tvazteca.com)")
	req.Header.Set("Referer", "https://envivo.tvazteca.com/")
	if c.cfg.AuthHeader != "" {
		req.Header.Set("Authorization", c.cfg.AuthHeader)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &UpstreamError{URL: targetURL, Message: err.Error(), Err: err}
	}
	defer resp.Body.Close()

	// Detect 3xx redirects (e.g. WAF/ShieldSquare/Cloudflare interstitials) without following or bypassing.
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		return nil, &UpstreamError{
			URL:        targetURL,
			StatusCode: resp.StatusCode,
			Location:   loc,
			WAFBlocked: isLikelyWAFRedirect(resp, loc),
			Message:    fmt.Sprintf("unexpected redirect to %s", loc),
		}
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, &UpstreamError{URL: targetURL, StatusCode: resp.StatusCode, Message: err.Error(), Err: err}
	}

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		lower := strings.ToLower(string(data[:min(len(data), 512)]))
		waf := strings.Contains(lower, "cloudflare") || strings.Contains(lower, "shieldsquare") ||
			strings.Contains(lower, "captcha") || strings.Contains(lower, "radware") ||
			strings.Contains(strings.ToLower(resp.Header.Get("Server")), "rdwr")
		return nil, &UpstreamError{
			URL:        targetURL,
			StatusCode: resp.StatusCode,
			WAFBlocked: waf,
			Message:    http.StatusText(resp.StatusCode),
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(data[:min(len(data), 200)]))
		return nil, &UpstreamError{
			URL:        targetURL,
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("%s: %s", http.StatusText(resp.StatusCode), snippet),
		}
	}

	return data, nil
}

func isLikelyWAFRedirect(resp *http.Response, loc string) bool {
	s := strings.ToLower(loc + " " + resp.Header.Get("Server"))
	return strings.Contains(s, "shieldsquare") || strings.Contains(s, "rdwr") ||
		strings.Contains(s, "captcha") || strings.Contains(s, "challenge") ||
		strings.Contains(s, "cloudflare") || resp.StatusCode == http.StatusFound
}

// GetReleaseConfig discovers the live Mediastream OTT release configuration in real time.
func (c *Client) GetReleaseConfig(ctx context.Context, forceRefresh bool) (*ReleaseConfig, error) {
	if !forceRefresh {
		c.mu.RLock()
		if c.releaseCache != nil && time.Now().Before(c.releaseCache.expiresAt) {
			val := c.releaseCache.value
			c.mu.RUnlock()
			return val, nil
		}
		c.mu.RUnlock()
	}

	v, err, _ := c.sf.Do("release-config", func() (any, error) {
		return c.fetchReleaseConfig(ctx)
	})
	if err != nil {
		return nil, err
	}
	return v.(*ReleaseConfig), nil
}

func (c *Client) fetchReleaseConfig(ctx context.Context) (*ReleaseConfig, error) {
	rawBoot, err := c.doRequest(ctx, http.MethodGet, c.cfg.BootstrapURL, nil, nil)
	if err != nil {
		return nil, err
	}

	var boot struct {
		Status string `json:"status"`
		Data   string `json:"data"`
	}
	if err := json.Unmarshal(rawBoot, &boot); err != nil || boot.Data == "" {
		return nil, &UpstreamError{URL: c.cfg.BootstrapURL, Message: "invalid OTT bootstrap payload", Err: err}
	}

	releaseURL := strings.TrimRight(boot.Data, "/") + "/release.json"
	rawRel, err := c.doRequest(ctx, http.MethodGet, releaseURL, nil, nil)
	if err != nil {
		return nil, err
	}

	var rel struct {
		Config struct {
			API struct {
				NextURL   string            `json:"nextUrl"`
				GraphPath string            `json:"graphPath"`
				Headers   map[string]string `json:"headers"`
			} `json:"api"`
			App struct {
				Account struct {
					AccountID string `json:"accountId"`
				} `json:"account"`
				EPGLives []struct {
					ID string `json:"_id"`
				} `json:"epgLives"`
			} `json:"app"`
			Assets struct {
				DarkLogo string `json:"darkLogo"`
			} `json:"assets"`
			Players struct {
				PlayerVod string `json:"playerVod"`
			} `json:"players"`
		} `json:"config"`
		Routes struct {
			Home struct {
				Components []struct {
					Components []struct {
						Name  string          `json:"name"`
						Props json.RawMessage `json:"props"`
					} `json:"components"`
				} `json:"components"`
			} `json:"Home"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(rawRel, &rel); err != nil {
		return nil, &UpstreamError{URL: releaseURL, Message: "invalid release.json payload", Err: err}
	}

	gqlURL := c.cfg.GraphQLURL
	if gqlURL == "" {
		gqlURL = strings.TrimRight(rel.Config.API.NextURL, "/") + rel.Config.API.GraphPath
	}
	clientID := c.cfg.ClientID
	if clientID == "" {
		clientID = rel.Config.API.Headers["x-client-id"]
	}

	rc := &ReleaseConfig{
		GraphQLURL:  gqlURL,
		ClientID:    clientID,
		AccountID:   rel.Config.App.Account.AccountID,
		PlayerVodID: rel.Config.Players.PlayerVod,
		LogoURL:     rel.Config.Assets.DarkLogo,
		FetchedAt:   time.Now(),
	}

	// Prefer Home HeroEPG order if present, fall back to config.app.epgLives
	seenLive := make(map[string]bool)
	for _, layout := range rel.Routes.Home.Components {
		for _, comp := range layout.Components {
			switch comp.Name {
			case "ComponentHeroEpg":
				var p struct {
					SelectedLives []string `json:"selectedLives"`
				}
				if json.Unmarshal(comp.Props, &p) == nil {
					for _, id := range p.SelectedLives {
						if id != "" && !seenLive[id] {
							seenLive[id] = true
							rc.LiveIDs = append(rc.LiveIDs, id)
						}
					}
				}
			case "ComponentHighlightEpisodesVideoSlider":
				var p struct {
					Episodes []struct {
						ID string `json:"id"`
					} `json:"episodes"`
				}
				if json.Unmarshal(comp.Props, &p) == nil {
					for _, ep := range p.Episodes {
						if ep.ID != "" {
							rc.HighlightEpisodeIDs = append(rc.HighlightEpisodeIDs, ep.ID)
						}
					}
				}
			case "ComponentSingleCategory":
				var p struct {
					CategoryID   string            `json:"categoryId"`
					ManagerLabel string            `json:"managerLabel"`
					LabelI18n    map[string]string `json:"managerLabelI18n"`
					Limit        int               `json:"limit"`
				}
				if json.Unmarshal(comp.Props, &p) == nil && p.CategoryID != "" {
					lbl := p.ManagerLabel
					if es := strings.TrimSpace(p.LabelI18n["es"]); es != "" {
						lbl = es
					}
					lim := p.Limit
					if lim <= 0 || lim > 12 {
						lim = 10
					}
					rc.HomeCategoryIDs = append(rc.HomeCategoryIDs, CategoryRef{
						ID:    p.CategoryID,
						Label: lbl,
						Limit: lim,
					})
				}
			}
		}
	}
	for _, l := range rel.Config.App.EPGLives {
		if l.ID != "" && !seenLive[l.ID] {
			seenLive[l.ID] = true
			rc.LiveIDs = append(rc.LiveIDs, l.ID)
		}
	}

	c.mu.Lock()
	c.releaseCache = &cacheEntry[*ReleaseConfig]{
		value:     rc,
		expiresAt: time.Now().Add(c.cfg.CatalogTTL),
	}
	c.mu.Unlock()
	return rc, nil
}

func (c *Client) postGraphQL(ctx context.Context, rc *ReleaseConfig, query string, variables map[string]any, out any) error {
	payload := map[string]any{
		"query":     query,
		"variables": variables,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	raw, err := c.doRequest(ctx, http.MethodPost, rc.GraphQLURL, body, map[string]string{
		"Content-Type":   "application/json",
		"x-client-id":    rc.ClientID,
		"x-ott-language": "es",
	})
	if err != nil {
		return err
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return &UpstreamError{URL: rc.GraphQLURL, Message: "invalid GraphQL JSON response", Err: err}
	}
	if len(env.Errors) > 0 && len(env.Data) == 0 {
		return &UpstreamError{URL: rc.GraphQLURL, Message: env.Errors[0].Message}
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return &UpstreamError{URL: rc.GraphQLURL, Message: "failed to decode GraphQL data", Err: err}
	}
	return nil
}

const queryLiveAccess = `query getLiveAccess($id: String!) {
  getLive(_id: $id) {
    _id
    name
    accessToken
  }
}`

// LiveStreamAuth holds fresh, short-lived playback URLs signed with a live accessToken.
type LiveStreamAuth struct {
	LiveID      string `json:"liveId"`
	Name        string `json:"name"`
	AccessToken string `json:"accessToken,omitempty"`
	HLSURL      string `json:"hlsUrl"`
	EmbedURL    string `json:"embedUrl"`
}

// GetLiveStreamAuth fetches a fresh per-session accessToken from GraphQL getLive so
// token-protected linear channels (e.g. Azteca UNO, Azteca 7) play without HTTP 401 errors.
func (c *Client) GetLiveStreamAuth(ctx context.Context, liveID string) (*LiveStreamAuth, error) {
	rc, err := c.GetReleaseConfig(ctx, false)
	if err != nil {
		return nil, err
	}

	var resp struct {
		GetLive *struct {
			ID          string `json:"_id"`
			Name        string `json:"name"`
			AccessToken string `json:"accessToken"`
		} `json:"getLive"`
	}
	if err := c.postGraphQL(ctx, rc, queryLiveAccess, map[string]any{"id": liveID}, &resp); err != nil {
		return nil, err
	}

	token := ""
	name := ""
	if resp.GetLive != nil {
		token = strings.TrimSpace(resp.GetLive.AccessToken)
		name = strings.TrimSpace(resp.GetLive.Name)
	}

	hlsQ := url.Values{}
	embedQ := url.Values{}
	if rc.PlayerVodID != "" {
		embedQ.Set("player", rc.PlayerVodID)
	}
	embedQ.Set("autoplay", "true")
	if token != "" {
		hlsQ.Set("access_token", token)
		embedQ.Set("access_token", token)
	}

	hlsURL := fmt.Sprintf("%s/live-stream-playlist/%s.m3u8", c.cfg.EmbedHost, liveID)
	if encoded := hlsQ.Encode(); encoded != "" {
		hlsURL += "?" + encoded
	}
	embedURL := fmt.Sprintf("%s/live-stream/%s?%s", c.cfg.EmbedHost, liveID, embedQ.Encode())

	return &LiveStreamAuth{
		LiveID:      liveID,
		Name:        name,
		AccessToken: token,
		HLSURL:      hlsURL,
		EmbedURL:    embedURL,
	}, nil
}

// GetLiveEPG fetches all live TV Azteca channels and their 24h schedules in real time.
func (c *Client) GetLiveEPG(ctx context.Context, forceRefresh bool) ([]LiveChannel, error) {
	if !forceRefresh {
		c.mu.RLock()
		if c.epgCache != nil && time.Now().Before(c.epgCache.expiresAt) {
			val := c.epgCache.value
			c.mu.RUnlock()
			return val, nil
		}
		c.mu.RUnlock()
	}

	v, err, _ := c.sf.Do("live-epg", func() (any, error) {
		rc, err := c.GetReleaseConfig(ctx, forceRefresh)
		if err != nil {
			return nil, err
		}
		return c.fetchLiveEPG(ctx, rc)
	})
	if err != nil {
		return nil, err
	}
	return v.([]LiveChannel), nil
}

const queryLivesEPG = `query getLivesEpg($page: Int = 1, $hours: Int, $ids: [String]) {
  getLives(ids: $ids) {
    _id
    logo
    name
    type
    alwaysOn
    schedules(hours: $hours, page: {limit: 0, page: $page}) {
      _id
      name
      date_start
      date_end
      description
      current
      isReplay
      show {
        _id
        title
        description
      }
      live {
        _id
        name
        dvr
        type
      }
    }
  }
}`

func (c *Client) fetchLiveEPG(ctx context.Context, rc *ReleaseConfig) ([]LiveChannel, error) {
	var resp struct {
		GetLives []struct {
			ID        string `json:"_id"`
			Logo      string `json:"logo"`
			Name      string `json:"name"`
			Type      string `json:"type"`
			AlwaysOn  bool   `json:"alwaysOn"`
			Schedules []struct {
				ID          string `json:"_id"`
				Name        string `json:"name"`
				DateStart   string `json:"date_start"`
				DateEnd     string `json:"date_end"`
				Description string `json:"description"`
				Current     bool   `json:"current"`
				IsReplay    bool   `json:"isReplay"`
				Show        *struct {
					ID          string `json:"_id"`
					Title       string `json:"title"`
					Description string `json:"description"`
				} `json:"show"`
				Live *struct {
					DVR bool `json:"dvr"`
				} `json:"live"`
			} `json:"schedules"`
		} `json:"getLives"`
	}

	err := c.postGraphQL(ctx, rc, queryLivesEPG, map[string]any{
		"page":  1,
		"hours": 24,
		"ids":   rc.LiveIDs,
	}, &resp)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]LiveChannel, len(resp.GetLives))
	for _, raw := range resp.GetLives {
		ch := LiveChannel{
			ID:       raw.ID,
			Name:     strings.TrimSpace(raw.Name),
			Logo:     raw.Logo,
			Type:     raw.Type,
			AlwaysOn: raw.AlwaysOn,
			HLSURL:   fmt.Sprintf("%s/live-stream-playlist/%s.m3u8", c.cfg.EmbedHost, raw.ID),
			EmbedURL: fmt.Sprintf("%s/live-stream/%s?player=%s&autoplay=true", c.cfg.EmbedHost, raw.ID, rc.PlayerVodID),
		}
		for _, s := range raw.Schedules {
			start, err1 := time.Parse(time.RFC3339, s.DateStart)
			end, err2 := time.Parse(time.RFC3339, s.DateEnd)
			if err1 != nil || err2 != nil {
				continue
			}
			desc := strings.TrimSpace(s.Description)
			showID, showTitle := "", ""
			if s.Show != nil {
				showID = s.Show.ID
				showTitle = strings.TrimSpace(s.Show.Title)
				if desc == "" {
					desc = strings.TrimSpace(s.Show.Description)
				}
			}
			dvr := false
			if s.Live != nil {
				dvr = s.Live.DVR
			}
			ch.Schedules = append(ch.Schedules, ScheduleSlot{
				ID:          s.ID,
				ChannelID:   raw.ID,
				ChannelName: ch.Name,
				Name:        strings.TrimSpace(s.Name),
				Description: desc,
				DateStart:   start,
				DateEnd:     end,
				Current:     s.Current,
				IsReplay:    s.IsReplay,
				ShowID:      showID,
				ShowTitle:   showTitle,
				DVR:         dvr,
			})
		}
		byID[raw.ID] = ch
	}

	// Preserve TV Azteca's official channel order from release.json
	ordered := make([]LiveChannel, 0, len(resp.GetLives))
	seen := make(map[string]bool)
	for _, id := range rc.LiveIDs {
		if ch, ok := byID[id]; ok {
			ordered = append(ordered, ch)
			seen[id] = true
		}
	}
	for _, raw := range resp.GetLives {
		if !seen[raw.ID] {
			ordered = append(ordered, byID[raw.ID])
		}
	}

	c.mu.Lock()
	c.epgCache = &cacheEntry[[]LiveChannel]{
		value:     ordered,
		expiresAt: time.Now().Add(c.cfg.EPGTTL),
	}
	c.mu.Unlock()
	return ordered, nil
}

func liveThumbURL(embedHost, accountID, liveID string) string {
	if accountID == "" || len(liveID) < 2 {
		return ""
	}
	suffix := liveID[len(liveID)-2:]
	return fmt.Sprintf("%s/thumbs/%s/live_stream/%s/thumb_%s.jpg", embedHost, accountID, suffix, liveID)
}

const queryNavCategories = `query getNavCategories {
  videos: getNavCategories(sort: {field: "name"}, type: VIDEO) {
    _id
    name
    slug
    image
  }
}`

const queryHighlightEpisodes = `query getHighlightEpisodes($ids: [String]!) {
  getEpisodes(ids: $ids) {
    _id
    slug
    title
    order
    description
    images
    content {
      ... on Media {
        _id
        duration
        type
      }
    }
    show {
      _id
      slug
      title
    }
  }
}`

const queryCategoryContent = `query getCategoryWithContent($id: String!, $limit: Int = 10) {
  getCategory(_id: $id) {
    _id
    name
    slug
    content(page: {limit: $limit}) {
      data {
        ... on Show {
          _id
          title
          description
          genres
          type
          slug
          isVertical
          details {
            rating
            yearRelease
            shortDescription
            images {
              cover
              landscape
              background
              logo
            }
          }
          totals {
            seasons
          }
        }
      }
    }
  }
}`

// GetHomeData aggregates Live EPG, Nav Categories, Highlights, and Home Rails in parallel.
func (c *Client) GetHomeData(ctx context.Context, forceRefresh bool) (*HomeData, error) {
	if !forceRefresh {
		c.mu.RLock()
		if c.homeCache != nil && time.Now().Before(c.homeCache.expiresAt) {
			val := c.homeCache.value
			c.mu.RUnlock()
			return val, nil
		}
		c.mu.RUnlock()
	}

	v, err, _ := c.sf.Do("home-data", func() (any, error) {
		rc, err := c.GetReleaseConfig(ctx, forceRefresh)
		if err != nil {
			return nil, err
		}

		home := &HomeData{
			FetchedAt: time.Now(),
			Source:    rc.GraphQLURL,
			PlayerID:  rc.PlayerVodID,
			LogoURL:   rc.LogoURL,
		}

		var (
			wg        sync.WaitGroup
			epgErr    error
			channels  []LiveChannel
			navCats   []Category
			highlights []Episode
		)

		// 1. Live channels + EPG
		wg.Add(1)
		go func() {
			defer wg.Done()
			channels, epgErr = c.GetLiveEPG(ctx, forceRefresh)
		}()

		// 2. Nav categories
		wg.Add(1)
		go func() {
			defer wg.Done()
			var r struct {
				Videos []struct {
					ID    string `json:"_id"`
					Name  string `json:"name"`
					Slug  string `json:"slug"`
					Image string `json:"image"`
				} `json:"videos"`
			}
			if err := c.postGraphQL(ctx, rc, queryNavCategories, nil, &r); err == nil {
				for _, cat := range r.Videos {
					navCats = append(navCats, Category{
						ID:    cat.ID,
						Name:  strings.TrimSpace(cat.Name),
						Slug:  cat.Slug,
						Image: cropImage(cat.Image, 480, 270),
					})
				}
			}
		}()

		// 3. Highlight episodes (Liga MX etc.)
		if len(rc.HighlightEpisodeIDs) > 0 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var r struct {
					GetEpisodes []rawEpisode `json:"getEpisodes"`
				}
				if err := c.postGraphQL(ctx, rc, queryHighlightEpisodes, map[string]any{"ids": rc.HighlightEpisodeIDs}, &r); err == nil {
					for _, ep := range r.GetEpisodes {
						highlights = append(highlights, ep.toEpisode(c.cfg.EmbedHost, rc.PlayerVodID))
					}
				}
			}()
		}

		// 4. First 6 curated Home category rails in parallel (keeps initial SSR payload tiny & fast!)
		maxRails := min(len(rc.HomeCategoryIDs), 6)
		rails := make([]*Category, maxRails)
		for i := 0; i < maxRails; i++ {
			ref := rc.HomeCategoryIDs[i]
			wg.Add(1)
			go func(idx int, cr CategoryRef) {
				defer wg.Done()
				cat, err := c.fetchCategoryByID(ctx, rc, cr.ID, cr.Limit)
				if err == nil && cat != nil && len(cat.Shows) > 0 {
					if cr.Label != "" {
						cat.Name = cr.Label
					}
					rails[idx] = cat
				}
			}(i, ref)
		}

		wg.Wait()

		if epgErr != nil {
			return nil, epgErr
		}
		home.Channels = channels
		home.NavCategories = navCats
		home.HighlightEpisodes = highlights
		for _, r := range rails {
			if r != nil {
				home.Rails = append(home.Rails, *r)
			}
		}

		c.mu.Lock()
		c.homeCache = &cacheEntry[*HomeData]{
			value:     home,
			expiresAt: time.Now().Add(c.cfg.EPGTTL),
		}
		c.mu.Unlock()
		return home, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*HomeData), nil
}

// GetCategoryBySlug fetches a single VOD category and its shows in real time.
func (c *Client) GetCategoryBySlug(ctx context.Context, slug string, forceRefresh bool) (*Category, error) {
	if !forceRefresh {
		c.mu.RLock()
		if ent, ok := c.catCache[slug]; ok && time.Now().Before(ent.expiresAt) {
			val := ent.value
			c.mu.RUnlock()
			return val, nil
		}
		c.mu.RUnlock()
	}

	home, err := c.GetHomeData(ctx, forceRefresh)
	if err != nil {
		return nil, err
	}
	var targetID string
	for _, cat := range home.NavCategories {
		if cat.Slug == slug || cat.ID == slug {
			targetID = cat.ID
			break
		}
	}
	if targetID == "" {
		targetID = slug
	}
	rc, err := c.GetReleaseConfig(ctx, false)
	if err != nil {
		return nil, err
	}

	v, err, _ := c.sf.Do("cat:"+targetID, func() (any, error) {
		cat, err := c.fetchCategoryByID(ctx, rc, targetID, 24)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		c.catCache[slug] = &cacheEntry[*Category]{
			value:     cat,
			expiresAt: time.Now().Add(c.cfg.CatalogTTL),
		}
		c.mu.Unlock()
		return cat, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*Category), nil
}

func (c *Client) fetchCategoryByID(ctx context.Context, rc *ReleaseConfig, id string, limit int) (*Category, error) {
	var r struct {
		GetCategory *struct {
			ID      string `json:"_id"`
			Name    string `json:"name"`
			Slug    string `json:"slug"`
			Content struct {
				Data []struct {
					ID          string   `json:"_id"`
					Title       string   `json:"title"`
					Description string   `json:"description"`
					Genres      []string `json:"genres"`
					Type        string   `json:"type"`
					Slug        string   `json:"slug"`
					IsVertical  bool     `json:"isVertical"`
					Details     *struct {
						Rating           any    `json:"rating"`
						YearRelease      any    `json:"yearRelease"`
						ShortDescription string `json:"shortDescription"`
						Images           *struct {
							Cover      string `json:"cover"`
							Landscape  string `json:"landscape"`
							Background string `json:"background"`
							Logo       string `json:"logo"`
						} `json:"images"`
					} `json:"details"`
					Totals *struct {
						Seasons int `json:"seasons"`
					} `json:"totals"`
				} `json:"data"`
			} `json:"content"`
		} `json:"getCategory"`
	}

	if err := c.postGraphQL(ctx, rc, queryCategoryContent, map[string]any{"id": id, "limit": limit}, &r); err != nil {
		return nil, err
	}
	if r.GetCategory == nil {
		return nil, &UpstreamError{URL: rc.GraphQLURL, StatusCode: http.StatusNotFound, Message: "category not found"}
	}

	cat := &Category{
		ID:   r.GetCategory.ID,
		Name: strings.TrimSpace(r.GetCategory.Name),
		Slug: r.GetCategory.Slug,
	}
	for _, s := range r.GetCategory.Content.Data {
		if s.ID == "" || s.Title == "" {
			continue
		}
		show := Show{
			ID:          s.ID,
			Slug:        s.Slug,
			Title:       strings.TrimSpace(s.Title),
			Description: strings.TrimSpace(s.Description),
			Genres:      s.Genres,
			Type:        s.Type,
			IsVertical:  s.IsVertical,
			Categories:  []string{cat.Name},
		}
		if s.Totals != nil {
			show.SeasonsCount = s.Totals.Seasons
		}
		if s.Details != nil {
			show.Rating = anyToString(s.Details.Rating)
			show.YearRelease = anyToString(s.Details.YearRelease)
			show.ShortDescription = strings.TrimSpace(s.Details.ShortDescription)
			if s.Details.Images != nil {
				bg := firstNonEmpty(s.Details.Images.Landscape, s.Details.Images.Background, s.Details.Images.Cover)
				cov := firstNonEmpty(s.Details.Images.Cover, s.Details.Images.Background, s.Details.Images.Landscape)
				show.LandscapeImage = cropImage(bg, 480, 270)
				show.CoverImage = cropImage(cov, 360, 480)
				show.LogoImage = s.Details.Images.Logo
			}
		}
		cat.Shows = append(cat.Shows, show)
	}
	return cat, nil
}

const queryShowInfo = `query getShowInfo($id: String!) {
  getShow(_id: $id) {
    _id
    title
    description
    genres
    type
    slug
    isVertical
    categories {
      name
    }
    details {
      shortDescription
      longSynopsis
      rating
      yearRelease
      images {
        background
        cover
        landscape
        logo
      }
    }
  }
}`

const querySeasons = `query getSeasons($id: String!) {
  getSeasons(show: $id) {
    _id
    title
    order
    count_episodes
  }
}`

const queryShowEpisodes = `query getShowEpisodes($season: String!, $page: Int!, $limit: Int = 18) {
  getEpisodesPaginated(season: $season, page: {page: $page, limit: $limit}) {
    total
    pages
    data {
      ... on ShowEpisode {
        _id
        slug
        title
        order
        description
        images
        content {
          ... on Media {
            _id
            duration
            type
          }
        }
        show {
          _id
          title
          slug
        }
      }
    }
  }
}`

type rawEpisode struct {
	ID          string   `json:"_id"`
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Order       int      `json:"order"`
	Description string   `json:"description"`
	Images      []string `json:"images"`
	Content     *struct {
		ID       string `json:"_id"`
		Duration int    `json:"duration"`
		Type     string `json:"type"`
	} `json:"content"`
	Show *struct {
		ID    string `json:"_id"`
		Slug  string `json:"slug"`
		Title string `json:"title"`
	} `json:"show"`
}

func (e rawEpisode) toEpisode(embedHost, playerID string) Episode {
	ep := Episode{
		ID:          e.ID,
		Slug:        e.Slug,
		Title:       strings.TrimSpace(e.Title),
		Description: strings.TrimSpace(e.Description),
		Order:       e.Order,
	}
	if len(e.Images) > 0 {
		ep.Image = cropImage(e.Images[0], 480, 270)
	}
	if e.Content != nil {
		ep.MediaID = e.Content.ID
		ep.DurationSec = e.Content.Duration
		if ep.MediaID != "" {
			ep.HLSURL = fmt.Sprintf("%s/video/%s.m3u8", embedHost, ep.MediaID)
			ep.EmbedURL = fmt.Sprintf("%s/embed/%s?player=%s&autoplay=true", embedHost, ep.MediaID, playerID)
		}
	}
	if e.Show != nil {
		ep.ShowSlug = e.Show.Slug
		ep.ShowTitle = strings.TrimSpace(e.Show.Title)
	}
	return ep
}

// GetShowDetail fetches a show, its seasons, and the episodes for the selected season & page.
func (c *Client) GetShowDetail(ctx context.Context, slug, seasonID string, page int, forceRefresh bool) (*ShowDetail, error) {
	if page < 1 {
		page = 1
	}
	cacheKey := fmt.Sprintf("%s|%s|%d", slug, seasonID, page)
	if !forceRefresh {
		c.mu.RLock()
		if ent, ok := c.showCache[cacheKey]; ok && time.Now().Before(ent.expiresAt) {
			val := ent.value
			c.mu.RUnlock()
			return val, nil
		}
		c.mu.RUnlock()
	}

	v, err, _ := c.sf.Do("show:"+cacheKey, func() (any, error) {
		rc, err := c.GetReleaseConfig(ctx, false)
		if err != nil {
			return nil, err
		}

		var infoResp struct {
			GetShow *struct {
				ID          string   `json:"_id"`
				Title       string   `json:"title"`
				Description string   `json:"description"`
				Genres      []string `json:"genres"`
				Type        string   `json:"type"`
				Slug        string   `json:"slug"`
				IsVertical  bool     `json:"isVertical"`
				Categories  []struct {
					Name string `json:"name"`
				} `json:"categories"`
				Details *struct {
					ShortDescription string `json:"shortDescription"`
					LongSynopsis     string `json:"longSynopsis"`
					Rating           any    `json:"rating"`
					YearRelease      any    `json:"yearRelease"`
					Images           *struct {
						Background string `json:"background"`
						Cover      string `json:"cover"`
						Landscape  string `json:"landscape"`
						Logo       string `json:"logo"`
					} `json:"images"`
				} `json:"details"`
			} `json:"getShow"`
		}
		if err := c.postGraphQL(ctx, rc, queryShowInfo, map[string]any{"id": slug}, &infoResp); err != nil {
			return nil, err
		}
		if infoResp.GetShow == nil {
			return nil, &UpstreamError{URL: rc.GraphQLURL, StatusCode: http.StatusNotFound, Message: "show not found"}
		}

		s := infoResp.GetShow
		show := Show{
			ID:          s.ID,
			Slug:        s.Slug,
			Title:       strings.TrimSpace(s.Title),
			Description: strings.TrimSpace(s.Description),
			Genres:      s.Genres,
			Type:        s.Type,
			IsVertical:  s.IsVertical,
		}
		for _, cat := range s.Categories {
			show.Categories = append(show.Categories, strings.TrimSpace(cat.Name))
		}
		if s.Details != nil {
			show.Rating = anyToString(s.Details.Rating)
			show.YearRelease = anyToString(s.Details.YearRelease)
			show.ShortDescription = strings.TrimSpace(s.Details.ShortDescription)
			if show.Description == "" {
				show.Description = strings.TrimSpace(s.Details.LongSynopsis)
			}
			if s.Details.Images != nil {
				bg := firstNonEmpty(s.Details.Images.Landscape, s.Details.Images.Background, s.Details.Images.Cover)
				cov := firstNonEmpty(s.Details.Images.Cover, s.Details.Images.Background, s.Details.Images.Landscape)
				show.LandscapeImage = cropImage(bg, 960, 540)
				show.CoverImage = cropImage(cov, 360, 480)
				show.LogoImage = s.Details.Images.Logo
			}
		}

		var seasResp struct {
			GetSeasons []struct {
				ID            string `json:"_id"`
				Title         string `json:"title"`
				Order         int    `json:"order"`
				CountEpisodes int    `json:"count_episodes"`
			} `json:"getSeasons"`
		}
		if err := c.postGraphQL(ctx, rc, querySeasons, map[string]any{"id": s.ID}, &seasResp); err != nil {
			return nil, err
		}

		detail := &ShowDetail{
			Show:        show,
			CurrentPage: page,
		}
		for _, se := range seasResp.GetSeasons {
			detail.Seasons = append(detail.Seasons, Season{
				ID:            se.ID,
				Title:         strings.TrimSpace(se.Title),
				Order:         se.Order,
				CountEpisodes: se.CountEpisodes,
			})
		}
		detail.Show.SeasonsCount = len(detail.Seasons)

		activeSeason := seasonID
		if activeSeason == "" && len(detail.Seasons) > 0 {
			activeSeason = detail.Seasons[0].ID
		}
		detail.ActiveSeasonID = activeSeason

		if activeSeason != "" {
			var epResp struct {
				GetEpisodesPaginated struct {
					Total int          `json:"total"`
					Pages int          `json:"pages"`
					Data  []rawEpisode `json:"data"`
				} `json:"getEpisodesPaginated"`
			}
			if err := c.postGraphQL(ctx, rc, queryShowEpisodes, map[string]any{
				"season": activeSeason,
				"page":   page,
				"limit":  18,
			}, &epResp); err == nil {
				detail.TotalEpisodes = epResp.GetEpisodesPaginated.Total
				detail.TotalPages = epResp.GetEpisodesPaginated.Pages
				for _, re := range epResp.GetEpisodesPaginated.Data {
					detail.Episodes = append(detail.Episodes, re.toEpisode(c.cfg.EmbedHost, rc.PlayerVodID))
				}
			}
		}

		c.mu.Lock()
		c.showCache[cacheKey] = &cacheEntry[*ShowDetail]{
			value:     detail,
			expiresAt: time.Now().Add(c.cfg.CatalogTTL),
		}
		c.mu.Unlock()
		return detail, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*ShowDetail), nil
}

// IsWAFError reports whether err is an UpstreamError caused by a WAF/anti-bot gate.
func IsWAFError(err error) (*UpstreamError, bool) {
	var ue *UpstreamError
	if errors.As(err, &ue) {
		return ue, ue.WAFBlocked
	}
	return nil, false
}

func anyToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == 0 {
			return ""
		}
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
		return fmt.Sprintf("%g", x)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", x))
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// cropImage appends width/height/compression params when serving from Mediastream's crop CDN.
func cropImage(raw string, w, h int) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "crop-platform-static.cdn.mdstrm.com") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Set("auto", "format,compress")
	q.Set("fit", "crop")
	q.Set("crop", "faces,center")
	q.Set("w", fmt.Sprintf("%d", w))
	q.Set("h", fmt.Sprintf("%d", h))
	u.RawQuery = q.Encode()
	return u.String()
}
