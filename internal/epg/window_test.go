package epg

import (
	"testing"
	"time"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/upstream"
)

func TestFormatClockESMidnightAndNoon(t *testing.T) {
	midnight := time.Date(2026, 12, 6, 0, 0, 0, 0, MexicoCityLoc)
	if got := FormatClockES(midnight); got != "12:00 a.m." {
		t.Fatalf("midnight = %q, want 12:00 a.m.", got)
	}
	noon := time.Date(2026, 12, 6, 12, 30, 0, 0, MexicoCityLoc)
	if got := FormatClockES(noon); got != "12:30 p.m." {
		t.Fatalf("noon = %q, want 12:30 p.m.", got)
	}
}

func TestBuildWindowComputesLiveProgressAndProjection(t *testing.T) {
	now := time.Date(2026, 12, 5, 22, 30, 0, 0, MexicoCityLoc)
	channels := []upstream.LiveChannel{
		{
			ID:   "ch1",
			Name: "Azteca UNO",
			Schedules: []upstream.ScheduleSlot{
				{
					ID:        "s1",
					Name:      "Hechos Noche",
					DateStart: now.Add(-30 * time.Minute),
					DateEnd:   now.Add(30 * time.Minute),
					Current:   true,
				},
				{
					ID:        "s2",
					Name:      "La Resolana",
					DateStart: now.Add(30 * time.Minute),
					DateEnd:   now.Add(90 * time.Minute),
				},
			},
		},
	}

	tl := BuildWindow(channels, now, "hoy", 0, "")
	if len(tl.Rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(tl.Rows))
	}
	row := tl.Rows[0]
	if row.NowPlaying == nil || row.NowPlaying.Name != "Hechos Noche" {
		t.Fatalf("unexpected NowPlaying: %+v", row.NowPlaying)
	}
	if row.NowPlaying.ProgressPct != 50 {
		t.Fatalf("expected 50%% live progress, got %d%%", row.NowPlaying.ProgressPct)
	}
	if row.NextUp == nil || row.NextUp.Name != "La Resolana" {
		t.Fatalf("unexpected NextUp: %+v", row.NextUp)
	}
	if len(row.VisibleSlots) != 2 {
		t.Fatalf("expected 2 visible slots, got %d", len(row.VisibleSlots))
	}
}
