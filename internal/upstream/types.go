package upstream

import "time"

// LiveChannel represents a TV Azteca live linear/FAST channel with its EPG schedule.
type LiveChannel struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Logo          string        `json:"logo"`
	Type          string        `json:"type"`
	AlwaysOn      bool          `json:"alwaysOn"`
	HLSURL        string        `json:"hlsUrl"`
	EmbedURL      string        `json:"embedUrl"`
	PreviewThumb  string        `json:"previewThumb"`
	Schedules     []ScheduleSlot `json:"schedules"`
}

// ScheduleSlot is a single EPG broadcast block on a live channel.
type ScheduleSlot struct {
	ID          string    `json:"id"`
	ChannelID   string    `json:"channelId"`
	ChannelName string    `json:"channelName"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	DateStart   time.Time `json:"dateStart"`
	DateEnd     time.Time `json:"dateEnd"`
	Current     bool      `json:"current"`
	IsReplay    bool      `json:"isReplay"`
	ShowID      string    `json:"showId,omitempty"`
	ShowTitle   string    `json:"showTitle,omitempty"`
	DVR         bool      `json:"dvr"`
}

// Category represents a VOD content category.
type Category struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Image string `json:"image"`
	Shows []Show `json:"shows,omitempty"`
}

// Show represents an on-demand TV show, novela, podcast, microdrama, or movie.
type Show struct {
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	ShortDescription string   `json:"shortDescription"`
	Type             string   `json:"type"`
	Genres           []string `json:"genres"`
	YearRelease      string   `json:"yearRelease"`
	Rating           string   `json:"rating"`
	SeasonsCount     int      `json:"seasonsCount"`
	CoverImage       string   `json:"coverImage"`
	LandscapeImage   string   `json:"landscapeImage"`
	LogoImage        string   `json:"logoImage"`
	IsVertical       bool     `json:"isVertical"`
	Categories       []string `json:"categories,omitempty"`
}

// Season represents a season/playlist within a show.
type Season struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Order         int    `json:"order"`
	CountEpisodes int    `json:"countEpisodes"`
}

// Episode represents a playable VOD episode.
type Episode struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Order       int    `json:"order"`
	Image       string `json:"image"`
	MediaID     string `json:"mediaId"`
	DurationSec int    `json:"durationSec"`
	HLSURL      string `json:"hlsUrl"`
	EmbedURL    string `json:"embedUrl"`
	ShowSlug    string `json:"showSlug"`
	ShowTitle   string `json:"showTitle"`
}

// HomeData aggregates the full TV Azteca En Vivo home experience in a single cached snapshot.
type HomeData struct {
	FetchedAt         time.Time     `json:"fetchedAt"`
	Source            string        `json:"source"`
	PlayerID          string        `json:"playerId"`
	LogoURL           string        `json:"logoUrl"`
	Channels          []LiveChannel `json:"channels"`
	NavCategories     []Category    `json:"navCategories"`
	HighlightEpisodes []Episode     `json:"highlightEpisodes"`
	Rails             []Category    `json:"rails"`
}

// ShowDetail holds complete show metadata, seasons, and the active season's episodes.
type ShowDetail struct {
	Show           Show      `json:"show"`
	Seasons        []Season  `json:"seasons"`
	ActiveSeasonID string    `json:"activeSeasonId"`
	Episodes       []Episode `json:"episodes"`
	TotalEpisodes  int       `json:"totalEpisodes"`
	TotalPages     int       `json:"totalPages"`
	CurrentPage    int       `json:"currentPage"`
}

// ReleaseConfig holds the dynamically discovered runtime config from Mediastream OTT.
type ReleaseConfig struct {
	GraphQLURL         string
	ClientID           string
	AccountID          string
	PlayerVodID        string
	LogoURL            string
	LiveIDs            []string
	HighlightEpisodeIDs []string
	HomeCategoryIDs    []CategoryRef
	FetchedAt          time.Time
}

// CategoryRef pairs a category ID with its configured home rail label & item limit.
type CategoryRef struct {
	ID    string
	Label string
	Limit int
}
