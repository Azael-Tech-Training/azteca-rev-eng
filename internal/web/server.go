package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/epg"
	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/upstream"
)

//go:embed templates/*.html
var templateFS embed.FS

// Server serves the TV Azteca En Vivo SSR web app, Datastar SSE routes, and Android TV JSON BFF.
type Server struct {
	upstream  *upstream.Client
	templates *template.Template
	staticFS  fs.FS
	mux       *http.ServeMux
}

// NewServer constructs the HTTP server with embedded templates and static assets.
func NewServer(client *upstream.Client, staticFS fs.FS) (*Server, error) {
	tmpl, err := template.New("root").Funcs(template.FuncMap{
		"formatDur": epg.FormatMediaDuration,
		"umamiWebsiteID": func() string {
			return strings.TrimSpace(os.Getenv("UMAMI_WEBSITE_ID"))
		},
		"umamiDomains": func() string {
			return strings.TrimSpace(os.Getenv("UMAMI_DOMAINS"))
		},
		"umamiScriptURL": func() string {
			if u := strings.TrimSpace(os.Getenv("UMAMI_SCRIPT_URL")); u != "" {
				return u
			}
			return "https://pulse.alacranium.com/script.js"
		},
	}).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}

	s := &Server{
		upstream:  client,
		templates: tmpl,
		staticFS:  staticFS,
		mux:       http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

func (s *Server) registerRoutes() {
	// Static assets + /favicon.ico (prevents console 404 errors in Lighthouse Best Practices)
	fileServer := http.FileServer(http.FS(s.staticFS))
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fileServer.ServeHTTP(w, r)
	})))
	s.mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
	s.mux.HandleFunc("GET /health", healthHandler)
	s.mux.HandleFunc("GET /healthz", healthHandler)

	// SSR HTML pages
	s.mux.HandleFunc("GET /{$}", s.handleHome)
	s.mux.HandleFunc("GET /epg", s.handleEPG)
	s.mux.HandleFunc("GET /secciones", s.handleSecciones)
	s.mux.HandleFunc("GET /categoria/{slug}", s.handleCategoria)
	s.mux.HandleFunc("GET /programa/{slug}", s.handleShow)
	s.mux.HandleFunc("GET /buscar", s.handleBuscar)

	// Datastar SSE endpoints (outer gzip skipped; datastar.WithCompression handles SSE compression)
	s.mux.HandleFunc("GET /sse/channel/{id}", s.handleSSEChannel)
	s.mux.HandleFunc("GET /sse/epg", s.handleSSEEPG)
	s.mux.HandleFunc("GET /sse/program/{liveId}/{schedId}", s.handleSSEProgram)
	s.mux.HandleFunc("GET /sse/player/live/{id}", s.handleSSEPlayLive)
	s.mux.HandleFunc("GET /sse/player/vod/{mediaId}", s.handleSSEPlayVOD)
	s.mux.HandleFunc("GET /sse/season/{slug}/{seasonId}", s.handleSSESeason)
	s.mux.HandleFunc("GET /sse/search", s.handleSSESearch)

	// Android TV / Native Kotlin Compose BFF JSON endpoints
	s.mux.HandleFunc("GET /api/v1/tv/home", s.handleAPITVHome)
	s.mux.HandleFunc("GET /api/v1/tv/epg", s.handleAPITVEPG)
	s.mux.HandleFunc("GET /api/v1/tv/live/{id}/stream", s.handleAPITVLiveStream)
	s.mux.HandleFunc("GET /api/v1/tv/shows/{slug}", s.handleAPITVShow)
	s.mux.HandleFunc("GET /api/v1/tv/manifest", s.handleAPITVManifest)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Clean production security headers
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")

	// CRITICAL per Datastar Go v1.2+ skill: skip outer gzip middleware on SSE routes!
	if strings.HasPrefix(r.URL.Path, "/sse/") || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		s.mux.ServeHTTP(w, r)
		return
	}

	gz := gzip.NewWriter(w)
	defer gz.Close()
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Add("Vary", "Accept-Encoding")
	s.mux.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, Writer: gz}, r)
}

func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	f, err := s.staticFS.Open("favicon.svg")
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = io.Copy(w, f)
}

func (s *Server) renderTemplate(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := s.templates.ExecuteTemplate(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *Server) writeHTML(w http.ResponseWriter, status int, data PageData) {
	html, err := s.renderTemplate("layout", data)
	if err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, html)
}

type gzipResponseWriter struct {
	http.ResponseWriter
	io.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	return g.Writer.Write(b)
}
