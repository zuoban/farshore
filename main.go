package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	address := os.Getenv("ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "data/farshore.sqlite"
	}
	data, err := openStore(path)
	if err != nil {
		return err
	}
	defer data.db.Close()

	var devFiles fs.FS
	if os.Getenv("DEV_MODE") == "true" {
		devFiles = os.DirFS("web")
	}
	rates := &exchangeRates{data: data, client: &http.Client{Timeout: 5 * time.Second}}
	handler, err := newRouter(data, newAccess(os.Getenv("ACCESS_CODE"), os.Getenv("COOKIE_SECURE") == "true"), rates, os.Getenv("MCP_TOKEN"), devFiles)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 45 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second,
	}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	syncDone := make(chan struct{})
	go func() {
		defer close(syncDone)
		rates.run(signals, exchangeSyncInterval)
	}()
	defer func() {
		stop()
		<-syncDone
	}()
	closed := make(chan error, 1)
	go func() {
		<-signals.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		closed <- server.Shutdown(ctx)
	}()
	log.Printf("Farshore · %s", address)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-closed
}
