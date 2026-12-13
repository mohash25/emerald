// Command emerald-demo runs the local Demo Task create and read workflow.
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
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const definitionPath = "internal/schema/testdata/apps/demo/demo/tasks/doctype/demo_task/demo_task.json"

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "loopback address for the local demo")
	flag.Parse()
	if err := run(*listen); err != nil {
		log.Fatal(err)
	}
}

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
	definition, err := os.ReadFile(definitionPath)
	if err != nil {
		return fmt.Errorf("read demo definition from the repository root: %w", err)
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
	handler, err := newDemo(startup, db, host, token, definition)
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
	log.Printf("Synced Demo Task from %s", definitionPath)
	log.Printf("Demo Task resource at http://%s/api/resource/Demo%%20Task", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdownDone
	return nil
}
