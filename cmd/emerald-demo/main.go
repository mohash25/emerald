// Command emerald-demo runs the local Emerald Desk and document API demo.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"emerald/internal/cache"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

const definitionRoot = "internal/schema/testdata/apps/demo/demo/tasks/doctype"

// main parses the demo's loopback address and reports startup failures.
func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "loopback address for the local demo")
	flag.Parse()
	if err := run(*listen); err != nil {
		log.Fatal(err)
	}
}

// run builds the demo site from its configured database and shuts down the HTTP server on a signal.
func run(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errors.New("listen address must include a loopback IP and port")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return errors.New("the demo listens on a loopback IP")
	}
	dsn, token := os.Getenv("EMERALD_DEMO_DSN"), os.Getenv("EMERALD_DEMO_TOKEN")
	if dsn == "" || token == "" {
		return errors.New("set EMERALD_DEMO_DSN and EMERALD_DEMO_TOKEN")
	}
	paths, err := filepath.Glob(filepath.Join(definitionRoot, "*", "*.json"))
	if err != nil || len(paths) == 0 {
		return errors.New("run from the repository root with the demo DocType definitions")
	}
	definitions := make([][]byte, 0, len(paths))
	for _, path := range paths {
		definition, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read demo definition: %w", err)
		}
		definitions = append(definitions, definition)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("open demo PostgreSQL database")
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := db.PingContext(startup); err != nil {
		return errors.New("connect to demo PostgreSQL database")
	}
	bridge, err := configuredRealtime()
	if err != nil {
		return err
	}
	if bridge != nil {
		defer bridge.Close()
	}
	var redisCache *redis.Client
	if redisURL := os.Getenv("EMERALD_CACHE_REDIS_URL"); redisURL != "" {
		redisCache, err = cache.Open(redisURL)
		if err != nil {
			return err
		}
		defer redisCache.Close()
	}
	readerToken := os.Getenv("EMERALD_DEMO_READER_TOKEN")
	handler, err := buildSite(startup, db, host, token, readerToken, readerToken == "", bridge, redisCache, definitions...)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	defer server.Close()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("Synced %d DocTypes from %s", len(definitions), definitionRoot)
	log.Printf("Emerald Desk at http://%s/desk", listener.Addr())
	log.Printf("Demo Task resource at http://%s/api/resource/Demo%%20Task", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdownDone
	return nil
}
