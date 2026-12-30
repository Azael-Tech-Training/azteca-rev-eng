package epg

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/upstream"
)

var MexicoCityLoc = loadMexicoCity()

func loadMexicoCity() *time.Location {
	loc, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		return time.FixedZone("CST", -6*3600)
	}
	return loc
}

// WindowSlot represents a single EPG block projected onto a 3-hour viewing window.
type WindowSlot struct {
	ID           string
	ChannelID    string
	ChannelName  string
	Name         string
	Description  string
	TimeLabel    string
	DurationText string
	StartPct     float64
	WidthPct     float64
	ProgressPct  int
	IsLive       bool
	IsPast       bool
	DVR          bool
	ShowTitle    string
}

// ChannelRow is one channel row in the windowed EPG timeline.
type ChannelRow struct {
	Index        int
	Channel      upstream.LiveChannel
	NowPlaying   *WindowSlot
	NextUp       *WindowSlot
	VisibleSlots []WindowSlot
}

// TimelineView is the complete server-computed EPG grid ready for SSR / Datastar SSE morphing.
type TimelineView struct {
	Now           time.Time
	WindowStart   time.Time
	WindowEnd     time.Time
	DayMode       string // "hoy" or "manana"
	OffsetHours   int
	Query         string
	TimeMarkers   []string
	NowLinePct    float64
	ShowNowLine   bool
	TotalChannels int
	Rows          []ChannelRow
}

// BuildWindow computes a clean 3-hour windowed EPG grid in Mexico City time so initial DOM stays tiny (< 900 nodes).
func BuildWindow(channels []upstream.LiveChannel, now time.Time, dayMode string, offsetHours int, query string) TimelineView {
	if now.IsZero() {
		now = time.Now()
	}
	localNow := now.In(MexicoCityLoc)

	if dayMode != "manana" {
		dayMode = "hoy"
	}
	if offsetHours < -6 {
		offsetHours = -6
	}
	if offsetHours > 21 {
		offsetHours = 21
	}

	var baseStart time.Time
	if dayMode == "manana" {
		tomorrow := localNow.AddDate(0, 0, 1)
		baseStart = time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 6, 0, 0, 0, MexicoCityLoc)
	} else {
		// Floor to current 30-minute boundary
		minFloor := (localNow.Minute() / 30) * 30
		baseStart = time.Date(localNow.Year(), localNow.Month(), localNow.Day(), localNow.Hour(), minFloor, 0, 0, MexicoCityLoc)
	}

	winStart := baseStart.Add(time.Duration(offsetHours) * time.Hour)
	winDur := 3 * time.Hour
	winEnd := winStart.Add(winDur)

	markers := make([]string, 0, 6)
	for i := 0; i < 6; i++ {
		t := winStart.Add(time.Duration(i) * 30 * time.Minute)
		markers = append(markers, FormatClockES(t))
	}

	showNow := !localNow.Before(winStart) && localNow.Before(winEnd)
	nowPct := 0.0
	if showNow {
		nowPct = (localNow.Sub(winStart).Seconds() / winDur.Seconds()) * 100.0
	}

	q := strings.ToLower(strings.TrimSpace(query))
	rows := make([]ChannelRow, 0, len(channels))

	for idx, ch := range channels {
		if q != "" && !channelMatches(ch, q) {
			continue
		}
		row := ChannelRow{
			Index:   idx + 1,
			Channel: ch,
		}

		for _, s := range ch.Schedules {
			sStart := s.DateStart.In(MexicoCityLoc)
			sEnd := s.DateEnd.In(MexicoCityLoc)
			if !sEnd.After(sStart) {
				continue
			}

			isLive := (!localNow.Before(sStart) && localNow.Before(sEnd)) || (s.Current && dayMode == "hoy" && localNow.Before(sEnd.Add(5*time.Minute)))
			progress := 0
			if isLive {
				elapsed := localNow.Sub(sStart).Seconds()
				total := sEnd.Sub(sStart).Seconds()
				if total > 0 {
					progress = int(math.Round(clamp((elapsed/total)*100, 0, 100)))
				}
			}

			slot := WindowSlot{
				ID:           s.ID,
				ChannelID:    ch.ID,
				ChannelName:  ch.Name,
				Name:         nonEmptyOr(s.Name, ch.Name),
				Description:  s.Description,
				TimeLabel:    fmt.Sprintf("%s – %s", FormatClockES(sStart), FormatClockES(sEnd)),
				DurationText: FormatDurationES(sEnd.Sub(sStart)),
				ProgressPct:  progress,
				IsLive:       isLive,
				IsPast:       !sEnd.After(localNow),
				DVR:          s.DVR,
				ShowTitle:    s.ShowTitle,
			}

			if isLive && row.NowPlaying == nil {
				cp := slot
				row.NowPlaying = &cp
			} else if row.NowPlaying != nil && row.NextUp == nil && !sStart.Before(localNow) {
				cp := slot
				row.NextUp = &cp
			}

			// Intersect with [winStart, winEnd]
			if !sEnd.After(winStart) || !sStart.Before(winEnd) {
				continue
			}
			clampedStart := sStart
			if clampedStart.Before(winStart) {
				clampedStart = winStart
			}
			clampedEnd := sEnd
			if clampedEnd.After(winEnd) {
				clampedEnd = winEnd
			}
			slot.StartPct = clamp((clampedStart.Sub(winStart).Seconds()/winDur.Seconds())*100.0, 0, 100)
			slot.WidthPct = clamp((clampedEnd.Sub(clampedStart).Seconds()/winDur.Seconds())*100.0, 8, 100-slot.StartPct)
			row.VisibleSlots = append(row.VisibleSlots, slot)
		}

		// Fallback if channel is 24/7 with no schedule slots for window
		if len(row.VisibleSlots) == 0 {
			fallback := WindowSlot{
				ID:           "live-" + ch.ID,
				ChannelID:    ch.ID,
				ChannelName:  ch.Name,
				Name:         ch.Name + " (Transmisión continua)",
				Description:  "Señal en vivo 24/7 disponible en TV Azteca En Vivo.",
				TimeLabel:    "En vivo 24/7",
				DurationText: "Continuo",
				StartPct:     0,
				WidthPct:     100,
				IsLive:       dayMode == "hoy",
			}
			if row.NowPlaying == nil {
				cp := fallback
				row.NowPlaying = &cp
			}
			row.VisibleSlots = append(row.VisibleSlots, fallback)
		} else if row.NowPlaying == nil && len(row.VisibleSlots) > 0 {
			cp := row.VisibleSlots[0]
			row.NowPlaying = &cp
		}

		rows = append(rows, row)
	}

	return TimelineView{
		Now:           localNow,
		WindowStart:   winStart,
		WindowEnd:     winEnd,
		DayMode:       dayMode,
		OffsetHours:   offsetHours,
		Query:         query,
		TimeMarkers:   markers,
		NowLinePct:    nowPct,
		ShowNowLine:   showNow,
		TotalChannels: len(channels),
		Rows:          rows,
	}
}

func channelMatches(ch upstream.LiveChannel, q string) bool {
	if strings.Contains(strings.ToLower(ch.Name), q) {
		return true
	}
	for _, s := range ch.Schedules {
		if strings.Contains(strings.ToLower(s.Name), q) || strings.Contains(strings.ToLower(s.Description), q) {
			return true
		}
	}
	return false
}

// FormatClockES formats a timestamp in clear Mexican 12-hour format (never "24:00 A.M.").
func FormatClockES(t time.Time) string {
	h := t.Hour()
	m := t.Minute()
	suffix := "a.m."
	if h >= 12 {
		suffix = "p.m."
	}
	h12 := h % 12
	if h12 == 0 {
		h12 = 12
	}
	return fmt.Sprintf("%d:%02d %s", h12, m, suffix)
}

// FormatDurationES formats a duration in concise Spanish (e.g. "1 h 30 min", "45 min").
func FormatDurationES(d time.Duration) string {
	mins := int(math.Round(d.Minutes()))
	if mins < 1 {
		return "En vivo"
	}
	h := mins / 60
	m := mins % 60
	if h == 0 {
		return fmt.Sprintf("%d min", m)
	}
	if m == 0 {
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

// FormatMediaDuration formats VOD seconds as "35:30" or "1:12:05".
func FormatMediaDuration(sec int) string {
	if sec <= 0 {
		return ""
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func nonEmptyOr(s, fallback string) string {
	if strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	return fallback
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
