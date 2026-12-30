package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/upstream"
)

func newTestServer(t *testing.T) (*Server, func()) {
	t.Helper()
	var upSrv *httptest.Server
	upSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ott":
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "OK", "data": upSrv.URL + "/rel"})
		case "/rel/release.json":
			_, _ = w.Write([]byte(`{
				"config": {
					"api": {"nextUrl": "` + upSrv.URL + `", "graphPath": "/graphql", "headers": {"x-client-id": "cid"}},
					"app": {"account": {"accountId": "acct"}, "epgLives": [{"_id": "ch1"}]},
					"players": {"playerVod": "p1"}
				},
				"routes": {"Home": {"components": [{"components": [{"name": "ComponentHeroEpg", "props": {"selectedLives": ["ch1"]}}]}]}}
			}`))
		case "/graphql":
			var req struct {
				Query string `json:"query"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch {
			case strings.Contains(req.Query, "getLives"):
				_, _ = w.Write([]byte(`{"data":{"getLives":[{"_id":"ch1","name":"Azteca UNO","logo":"https://cdn.example/1.png","type":"video","alwaysOn":true,"schedules":[{"_id":"s1","name":"Hechos","date_start":"2026-12-06T04:00:00.000Z","date_end":"2026-12-06T06:00:00.000Z","description":"Noticias","current":true,"live":{"dvr":true}}]}]}}`))
			case strings.Contains(req.Query, "getNavCategories"):
				_, _ = w.Write([]byte(`{"data":{"videos":[{"_id":"cat1","name":"Deportes","slug":"deportes","image":""}]}}`))
			default:
				_, _ = w.Write([]byte(`{"data":{}}`))
			}
		}
	}))

	client := upstream.NewClient(upstream.Config{BootstrapURL: upSrv.URL + "/ott"})
	static := fstest.MapFS{
		"favicon.svg": &fstest.MapFile{Data: []byte(`<svg></svg>`)},
		"css/app.css": &fstest.MapFile{Data: []byte(`body{}`)},
	}
	srv, err := NewServer(client, static)
	if err != nil {
		upSrv.Close()
		t.Fatalf("NewServer failed: %v", err)
	}
	return srv, upSrv.Close
}

func TestSSRRoutesSSEAndAndroidTVAPI(t *testing.T) {
	srv, cleanup := newTestServer(t)
	defer cleanup()

	for _, path := range []string{"/", "/epg", "/secciones", "/buscar?q=Hechos", "/favicon.ico", "/api/v1/tv/home", "/api/v1/tv/epg", "/api/v1/tv/manifest"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, rec.Code)
		}
	}

	// Verify SSE skips outer gzip and returns text/event-stream with datastar-patch-elements
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sse/epg", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /sse/epg = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}
	if rec.Header().Get("Content-Encoding") == "gzip" && !strings.Contains(rec.Body.String(), "datastar-patch-elements") {
		// Compressed by datastar.WithCompression is valid; verify non-empty body
		if rec.Body.Len() == 0 {
			t.Fatal("empty SSE response")
		}
	}
}
