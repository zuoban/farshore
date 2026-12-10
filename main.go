package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web/index.html web/dist/app.css web/dist/app.js web/dev-reload.js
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
	code := os.Getenv("ACCESS_CODE")
	if err := validateAccessConfig(address, code, os.Getenv("ALLOW_UNAUTHENTICATED") == "true"); err != nil {
		return err
	}
	rateMaxAge := defaultQuoteRateMaxAge
	if value := os.Getenv("QUOTE_RATE_MAX_AGE"); value != "" {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return errors.New("QUOTE_RATE_MAX_AGE 须为正数时长，例如 30m")
		}
		rateMaxAge = duration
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
	data.quoteRateMaxAge = rateMaxAge

	var devFiles fs.FS
	if os.Getenv("DEV_MODE") == "true" {
		devFiles = os.DirFS("web")
	}
	rates := &exchangeRates{data: data, client: &http.Client{Timeout: 5 * time.Second}}
	handler, err := newRouter(data, newAccess(code, os.Getenv("COOKIE_SECURE") == "true"), rates, os.Getenv("MCP_TOKEN"), devFiles)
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

func validateAccessConfig(address, code string, allowUnauthenticated bool) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, _ := netip.ParseAddr(host)
	if code != "" || allowUnauthenticated || ip.Unmap().IsLoopback() {
		return nil
	}
	return errors.New("监听非回环地址时须设置 ACCESS_CODE，或明确设置 ALLOW_UNAUTHENTICATED=true")
}
