// Command pastego shares text and files that destroy themselves: encrypted
// in the browser, kept in Redis only as ciphertext, gone after a set number
// of views or a set time. The same binary is the server and a command-line
// client (pastego send, open, delete).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/dbaio/pastego/internal/config"
	"github.com/dbaio/pastego/internal/server"
	"github.com/dbaio/pastego/internal/store"
	"github.com/dbaio/pastego/web"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck": // used by the Docker HEALTHCHECK (no shell in the image)
			os.Exit(healthcheck())
		case "send":
			os.Exit(send(os.Args[2:]))
		case "open":
			os.Exit(open(os.Args[2:]))
		case "delete":
			os.Exit(del(os.Args[2:]))
		case "version", "-v", "--version":
			fmt.Println(version)
			return
		case "help", "-h", "--help":
			usage()
			return
		default:
			fmt.Fprintf(os.Stderr, "pastego: unknown command %q\n\n", os.Args[1])
			usage()
			os.Exit(2)
		}
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `pastego shares text and files that destroy themselves.

  pastego                     run the server (settings from the environment, see README)
  pastego send [flags] [file…] share stdin and/or files; prints the link
  pastego open [flags] <link> print a secret, save its files
  pastego delete <link> [key] destroy a secret (as its creator, or a recipient)
  pastego version

Run a command with -h for its flags.
`)
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setupLogging(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(opts)
	defer rdb.Close()
	if err := waitForRedis(ctx, rdb); err != nil {
		return err
	}

	srv, err := server.New(cfg, store.New(rdb), web.FS(), version)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}

	errc := make(chan error, 1)
	go func() {
		slog.Info("listening",
			"addr", cfg.ListenAddr, "version", version, "redis", opts.Addr,
			"max_ttl", cfg.MaxTTL.String(), "max_views", cfg.MaxViews,
			"max_text", cfg.MaxTextSize, "max_file", cfg.MaxFileSize, "max_files", cfg.MaxFiles,
			"allowed_networks", len(cfg.AllowedNetworks), "create_networks", len(cfg.CreateNetworks))
		errc <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownWait)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func waitForRedis(ctx context.Context, rdb *redis.Client) error {
	for attempt := 1; ; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := rdb.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			return nil
		}
		if attempt >= 30 {
			return fmt.Errorf("redis unreachable: %w", err)
		}
		slog.Warn("waiting for redis", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func setupLogging(cfg config.Config) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler = slog.NewTextHandler(os.Stdout, opts)
	if strings.EqualFold(cfg.LogFormat, "json") {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
}

func healthcheck() int {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "status", resp.StatusCode)
		return 1
	}
	return 0
}
