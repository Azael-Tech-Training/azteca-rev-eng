package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/upstream"
	"github.com/Azael-Tech-Training/azteca-rev-eng/internal/web"
	webassets "github.com/Azael-Tech-Training/azteca-rev-eng/web"
)

var version = "dev"

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8085"
		}
		addr = ":" + port
	}

	client := upstream.NewClient(upstream.ConfigFromEnv())

	srvHandler, err := web.NewServer(client, webassets.StaticFS())
	if err != nil {
		log.Fatalf("failed to initialize web server: %v", err)
	}

	// Warm initial cache asynchronously on startup so the first stakeholder demo hit is instant.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if home, err := client.GetHomeData(ctx, false); err != nil {
			log.Printf("initial cache warmup warning: %v", err)
		} else {
			log.Printf("warmed live TV Azteca cache: %d channels, %d VOD rails, %d highlights",
				len(home.Channels), len(home.Rails), len(home.HighlightEpisodes))
		}
	}()

	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srvHandler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("TV Azteca En Vivo (%s) listening on http://localhost%s", version, addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
