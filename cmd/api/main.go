package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/GusMartins499/sqlite-wal-lab/internal/api"
	"github.com/GusMartins499/sqlite-wal-lab/internal/store"
)

func main() {
	journal := flag.String("journal", "wal", "SQLite journal mode: wal or delete")
	dbPath := flag.String("db", "app.db", "database file")
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	conns := flag.Int("conns", 16, "max open SQLite connections")
	flag.Parse()

	s, err := store.Open(*dbPath, *journal, *conns)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	srv := &http.Server{Addr: *addr, Handler: api.New(s)}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("api listening on %s (journal_mode=%s, db=%s)", *addr, *journal, *dbPath)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
