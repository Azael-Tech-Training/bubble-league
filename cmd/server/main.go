package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/historietoon-corp/bubble-league/internal/room"
	"github.com/historietoon-corp/bubble-league/internal/web"
)

var version = "dev"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	staticDir := os.Getenv("BUBBLE_LEAGUE_STATIC_DIR")
	if staticDir == "" {
		staticDir = "./web/static"
	}
	baseURL := os.Getenv("BUBBLE_LEAGUE_BASE_URL")

	hub := room.NewHub(room.DefaultTimings())
	defer hub.Close()

	srv := &http.Server{
		Addr: ":" + port,
		Handler: web.NewServerWithOptions(hub, web.Options{
			StaticDir: staticDir,
			BaseURL:   baseURL,
			Version:   version,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Bubble League (%s) listening on http://localhost:%s", version, port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
