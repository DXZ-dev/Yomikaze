// Command mangaku runs a self-hosted manga server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"mangaku/internal/app"
	"mangaku/internal/config"
	"mangaku/internal/db"
	"mangaku/internal/server"
	"mangaku/internal/source"
	"mangaku/web"
)

// version is overridden at build time: -ldflags "-X main.version=v1.0.0"
var version = "dev"

func usage() {
	fmt.Fprintf(os.Stderr, `Mangaku %s — servidor de manga autoalojado

Uso:
  mangaku [opciones]                  inicia el servidor
  mangaku passwd <usuario> <clave>    cambia la contraseña de un usuario
  mangaku healthcheck                 sale con código 0 si el servidor responde
  mangaku version

Opciones (también por variables de entorno MANGAKU_*):
`, version)
	flag.PrintDefaults()
}

func main() {
	cfg := config.Load()
	flag.StringVar(&cfg.Addr, "addr", cfg.Addr, "dirección de escucha (MANGAKU_ADDR)")
	flag.StringVar(&cfg.DataDir, "data", cfg.DataDir, "carpeta de datos (MANGAKU_DATA)")
	flag.StringVar(&cfg.LibraryDir, "library", cfg.LibraryDir, "carpeta con manga local, opcional (MANGAKU_LIBRARY)")
	flag.StringVar(&cfg.SourcesDir, "sources", cfg.SourcesDir, "carpeta con fuentes JSON extra (MANGAKU_SOURCES)")
	flag.Usage = usage
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	args := flag.Args()
	if len(args) > 0 {
		switch args[0] {
		case "version":
			fmt.Println(version)
			return
		case "audit-covers", "repair-covers":
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			repairFile := ""
			if args[0] == "repair-covers" {
				if len(args) != 2 {
					log.Error("repair-covers requires a candidate file")
					os.Exit(2)
				}
				repairFile = args[1]
			}
			if err := auditCovers(ctx, cfg, log, repairFile); err != nil {
				log.Error("cover audit failed", "error", err)
				os.Exit(1)
			}
			return
		case "healthcheck":
			if err := healthcheck(cfg.Addr); err != nil {
				fmt.Fprintln(os.Stderr, "unhealthy:", err)
				os.Exit(1)
			}
			return
		case "verify-admins":
			if len(args) != 2 {
				usage()
				os.Exit(2)
			}
			d, err := db.Open(filepath.Join(cfg.DataDir, "mangaku.db"))
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			a := &app.App{Cfg: cfg, DB: d}
			notes, err := a.SendAdminVerifications(strings.TrimRight(args[1], "/"))
			for _, n := range notes {
				fmt.Println(n)
			}
			d.Close()
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		case "migrate-engine": // reescribe las referencias de Suwayomi por las del motor propio (una sola vez)
			dry := len(args) > 1 && args[1] == "--dry-run"
			d, err := db.Open(filepath.Join(cfg.DataDir, "mangaku.db"))
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			a := &app.App{Cfg: cfg, DB: d}
			m, c, err := a.MigrateToEngine(context.Background(), cfg.SuwayomiURL, cfg.SuwayomiAuth, dry)
			d.Close()
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			fmt.Printf("obras: %d, capítulos: %d (simulación: %v)\n", m, c, dry)
			return
		case "passwd":
			if len(args) != 3 {
				usage()
				os.Exit(2)
			}
			if err := passwd(cfg, args[1], args[2]); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			fmt.Println("contraseña actualizada")
			return
		default:
			usage()
			os.Exit(2)
		}
	}

	if err := run(cfg, log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func healthcheck(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := &http.Client{Timeout: 4 * time.Second}
	resp, err := c.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// bridgeLoop keeps the Suwayomi sources in sync (extensions can be installed
// later, and Suwayomi may start after Mangaku).
func bridgeLoop(ctx context.Context, cfg config.Config, reg *source.Registry, log *slog.Logger) {
	last := -1
	for {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		var srcs []source.Source
		var err error
		if cfg.EngineURL != "" { // motor propio: sustituye al puente Suwayomi con los mismos ids
			srcs, err = source.DiscoverEngine(cctx, cfg.EngineURL)
		} else {
			srcs, err = source.DiscoverSuwayomi(cctx, cfg.SuwayomiURL, cfg.SuwayomiAuth)
		}
		cancel()
		wait := 10 * time.Minute
		if err != nil {
			if last != -2 {
				log.Warn("puente Suwayomi no disponible, reintentando", "url", cfg.SuwayomiURL, "err", err)
			}
			last, wait = -2, 30*time.Second
		} else {
			reg.ReplaceGroup("sw-", srcs)
			if len(srcs) != last {
				log.Info("puente Suwayomi activo", "url", cfg.SuwayomiURL, "fuentes", len(srcs))
			}
			last = len(srcs)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func passwd(cfg config.Config, user, pass string) error {
	d, err := db.Open(filepath.Join(cfg.DataDir, "mangaku.db"))
	if err != nil {
		return err
	}
	defer d.Close()
	a := &app.App{Cfg: cfg, DB: d}
	return a.SetPassword(user, pass)
}

func run(cfg config.Config, log *slog.Logger) error {
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return err
	}
	d, err := db.Open(filepath.Join(cfg.DataDir, "mangaku.db"))
	if err != nil {
		return fmt.Errorf("base de datos: %w", err)
	}
	defer d.Close()

	reg := source.NewRegistry(log)
	reg.Register(source.NewMangaDex())
	if cfg.LibraryDir != "" {
		if l, err := source.NewLocal(cfg.LibraryDir); err != nil {
			log.Warn("biblioteca local desactivada", "dir", cfg.LibraryDir, "err", err)
		} else {
			reg.Register(l)
			log.Info("biblioteca local activa", "dir", cfg.LibraryDir)
		}
	}
	reg.LoadDir(cfg.SourcesDir)

	ctxB, stopB := context.WithCancel(context.Background())
	defer stopB()
	if cfg.SuwayomiURL != "" || cfg.EngineURL != "" {
		go bridgeLoop(ctxB, cfg, reg, log)
	}

	a, err := app.New(cfg, d, reg, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a.Start(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(a, web.FS(), version).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	log.Info("Mangaku listo", "version", version, "addr", ln.Addr().String(), "data", cfg.DataDir)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("apagando...")
		sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
	return nil
}
