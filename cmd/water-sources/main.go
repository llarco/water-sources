package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/llarco/water-sources/pkg/db"
	"github.com/llarco/water-sources/pkg/ingest"
	"github.com/llarco/water-sources/pkg/server"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = strings.ToLower(strings.TrimSpace(os.Args[1]))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := db.ConfigFromEnv()
	log.Printf("connecting to postgres at %s:%s (target db: %s)", cfg.Host, cfg.Port, cfg.Database)
	pool, err := db.EnsureDatabaseAndMigrate(ctx, cfg)
	if err != nil {
		log.Fatalf("database bootstrap failed: %v", err)
	}
	defer pool.Close()
	log.Printf("database %q ready with PostGIS schema", cfg.Database)

	counties := ingest.ParseCounties(os.Getenv("INGEST_COUNTIES"))
	ingestor := ingest.NewRunner(pool)

	switch cmd {
	case "migrate":
		log.Printf("migrations complete")
		return
	case "ingest":
		if err := ingestor.Run(ctx, ingest.Options{Counties: counties}); err != nil {
			log.Fatalf("ingest failed: %v", err)
		}
		return
	case "serve":
		// If database has no service boundaries yet and AUTO_INGEST_ON_EMPTY=true, trigger initial ingest in background.
		if strings.EqualFold(strings.TrimSpace(os.Getenv("AUTO_INGEST_ON_EMPTY")), "true") {
			var boundaryCount int
			if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM service_boundaries`).Scan(&boundaryCount); err == nil && boundaryCount == 0 {
				log.Printf("database has 0 service boundaries; starting initial Bay Area data ingest in background...")
				go func() {
					if err := ingestor.Run(context.Background(), ingest.Options{Counties: counties}); err != nil {
						log.Printf("initial background ingest failed: %v", err)
					}
				}()
			}
		}

		port := strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = "8080"
		}
		staticDir := strings.TrimSpace(os.Getenv("STATIC_DIR"))
		srv := server.New(pool, ingestor, staticDir, counties)
		go srv.WarmCache(context.Background())

		httpServer := &http.Server{
			Addr:              ":" + port,
			Handler:           srv.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       60 * time.Second,
		}

		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(shutdownCtx)
		}()

		log.Printf("water-sources listening on :%s (staticDir=%q, counties=%v)", port, staticDir, counties)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	default:
		log.Fatalf("unknown command %q (expected serve | migrate | ingest)", cmd)
	}
}
