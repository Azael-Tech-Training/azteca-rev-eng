package upstream

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRealTimeFetchCacheSingleflightAndRefresh(t *testing.T) {
	var releaseHits atomic.Int32
	var gqlHits atomic.Int32

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ott":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status": "OK",
				"data":   srv.URL + "/web/test-app",
			})
		case "/web/test-app/release.json":
			releaseHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"config": {
					"api": {"nextUrl": "` + srv.URL + `", "graphPath": "/graphql", "headers": {"x-client-id": "test-client"}},
					"app": {"account": {"accountId": "acct123"}, "epgLives": [{"_id": "live1"}]},
					"assets": {"darkLogo": "https://cdn.example/logo.png"},
					"players": {"playerVod": "player1"}
				},
				"routes": {"Home": {"components": [{"components": [{"name": "ComponentHeroEpg", "props": {"selectedLives": ["live1"]}}]}]}}
			}`))
		case "/graphql":
			if r.Header.Get("x-client-id") != "test-client" {
				http.Error(w, "missing x-client-id", http.StatusUnauthorized)
				return
			}
			gqlHits.Add(1)
			time.Sleep(25 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"data": {
					"getLives": [{
						"_id": "live1",
						"logo": "https://cdn.example/aztecauno.png",
						"name": "Azteca UNO",
						"type": "video",
						"alwaysOn": true,
						"schedules": [{
							"_id": "sched1",
							"name": "Hechos Noche",
							"date_start": "2026-12-06T04:00:00.000Z",
							"date_end": "2026-12-06T05:00:00.000Z",
							"description": "Noticias en vivo",
							"current": true,
							"isReplay": false,
							"live": {"dvr": true}
						}]
					}]
				}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{
		BootstrapURL: srv.URL + "/ott",
		EmbedHost:    "https://mdstrm.com",
		EPGTTL:       1 * time.Minute,
		CatalogTTL:   5 * time.Minute,
	})

	// 1. Concurrent requests must deduplicate via singleflight.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			chs, err := c.GetLiveEPG(context.Background(), false)
			if err != nil {
				t.Errorf("GetLiveEPG failed: %v", err)
				return
			}
			if len(chs) != 1 || chs[0].Name != "Azteca UNO" {
				t.Errorf("unexpected channels: %+v", chs)
			}
			if chs[0].HLSURL != "https://mdstrm.com/live-stream-playlist/live1.m3u8" {
				t.Errorf("unexpected HLS URL: %s", chs[0].HLSURL)
			}
		}()
	}
	wg.Wait()

	if got := gqlHits.Load(); got != 1 {
		t.Fatalf("expected 1 singleflight GraphQL hit, got %d", got)
	}

	// 2. Cached call hits 0 times.
	if _, err := c.GetLiveEPG(context.Background(), false); err != nil {
		t.Fatalf("cached GetLiveEPG failed: %v", err)
	}
	if got := gqlHits.Load(); got != 1 {
		t.Fatalf("expected cache hit with 1 total GraphQL call, got %d", got)
	}

	// 3. Force refresh bypasses TTL cache.
	if _, err := c.GetLiveEPG(context.Background(), true); err != nil {
		t.Fatalf("forceRefresh GetLiveEPG failed: %v", err)
	}
	if got := gqlHits.Load(); got != 2 {
		t.Fatalf("expected 2 GraphQL calls after force refresh, got %d", got)
	}
	if got := releaseHits.Load(); got != 2 {
		t.Fatalf("expected 2 release.json calls after force refresh, got %d", got)
	}
}

func TestClientDetectsWAFRedirectWithoutBypassing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "rdwr")
		w.Header().Set("Location", "https://example.com/challenge?ssk=support@shieldsquare.com")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()

	c := NewClient(Config{BootstrapURL: srv.URL + "/ott"})
	_, err := c.GetReleaseConfig(context.Background(), true)
	if err == nil {
		t.Fatal("expected WAF error, got nil")
	}
	ue, isWAF := IsWAFError(err)
	if !isWAF || ue == nil {
		t.Fatalf("expected IsWAFError=true, got err=%v", err)
	}
	if ue.StatusCode != http.StatusFound {
		t.Fatalf("expected HTTP 302, got %d", ue.StatusCode)
	}
}

func TestGetLiveStreamAuthSignsHLSAndEmbedURLs(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ott":
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "OK", "data": srv.URL + "/rel"})
		case "/rel/release.json":
			_, _ = w.Write([]byte(`{"config":{"api":{"nextUrl":"` + srv.URL + `","graphPath":"/graphql","headers":{"x-client-id":"cid"}},"players":{"playerVod":"p123"}}}`))
		case "/graphql":
			_, _ = w.Write([]byte(`{"data":{"getLive":{"_id":"67da2951a9abb4cba6221759","name":"Azteca UNO","accessToken":"tok_abc123"}}}`))
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BootstrapURL: srv.URL + "/ott", EmbedHost: "https://mdstrm.com"})
	auth, err := c.GetLiveStreamAuth(context.Background(), "67da2951a9abb4cba6221759")
	if err != nil {
		t.Fatalf("GetLiveStreamAuth failed: %v", err)
	}
	wantHLS := "https://mdstrm.com/live-stream-playlist/67da2951a9abb4cba6221759.m3u8?access_token=tok_abc123"
	if auth.HLSURL != wantHLS {
		t.Fatalf("HLSURL = %q, want %q", auth.HLSURL, wantHLS)
	}
	if auth.AccessToken != "tok_abc123" {
		t.Fatalf("AccessToken = %q, want tok_abc123", auth.AccessToken)
	}
}
