package embedded

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"rill/internal/config"
	"rill/internal/server"
)

const (
	defaultBestBlogsCatalogURL = "https://cdn.jsdelivr.net/gh/ginobefun/BestBlogs@main/opml/bestblogs_wechat2rss_opml_all.opml"
	defaultUserAgent           = "Rill/0.1"
	defaultMediaMaxBytes       = int64(2) << 30
)

// Config configures an embedded single-user Rill backend running on loopback.
type Config struct {
	DataDir             string
	CacheDir            string
	Timezone            string
	OutboundUserAgent   string
	BestBlogsCatalogURL string
	LogLevel            string
	MediaMaxBytes       int64
	Logger              *slog.Logger
	DisableScheduler    bool
	DisableInitialFetch bool
	DisableBackfill     bool
}

// Server wraps an embedded Rill HTTP server and SQLite backend for desktop standalone builds.
type Server struct {
	app        *server.App
	httpServer *http.Server
	baseURL    string
	dataDir    string
	cacheDir   string
	closeOnce  sync.Once
}

// DefaultDataDir returns the cross-platform per-user directory for persistent Rill data.
func DefaultDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "rill-desktop", "data")
}

// DefaultCacheDir returns the cross-platform per-user directory for Rill media cache files.
func DefaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "rill-desktop", "cache", "media")
}

// Start boots an embedded Rill backend on a free 127.0.0.1 port without OIDC authentication.
func Start(ctx context.Context, cfg Config) (*Server, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	dataDir := strings.TrimSpace(cfg.DataDir)
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	cacheDir := strings.TrimSpace(cfg.CacheDir)
	if cacheDir == "" {
		cacheDir = DefaultCacheDir()
	}
	var err error
	if dataDir, err = filepath.Abs(dataDir); err != nil {
		return nil, fmt.Errorf("resolve data dir: %w", err)
	}
	if cacheDir, err = filepath.Abs(cacheDir); err != nil {
		return nil, fmt.Errorf("resolve cache dir: %w", err)
	}

	tz := strings.TrimSpace(cfg.Timezone)
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	ua := strings.TrimSpace(cfg.OutboundUserAgent)
	if ua == "" {
		ua = defaultUserAgent
	}
	catalog := strings.TrimSpace(cfg.BestBlogsCatalogURL)
	if catalog == "" {
		catalog = defaultBestBlogsCatalogURL
	}
	mediaMax := cfg.MediaMaxBytes
	if mediaMax <= 0 {
		mediaMax = defaultMediaMaxBytes
	}
	logLevel := strings.TrimSpace(cfg.LogLevel)
	if logLevel == "" {
		logLevel = "info"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen loopback: %w", err)
	}

	serverCfg := config.Config{
		Listen:              ln.Addr().String(),
		DataDir:             dataDir,
		CacheDir:            cacheDir,
		SessionTTL:          365 * 24 * time.Hour,
		LogLevel:            logLevel,
		MediaMaxBytes:       mediaMax,
		OutboundUserAgent:   ua,
		Timezone:            tz,
		BestBlogsCatalogURL: catalog,
	}

	app, err := server.NewWithOptions(ctx, serverCfg, server.Options{
		DisableAuth:         true,
		DisableScheduler:    cfg.DisableScheduler,
		DisableInitialFetch: cfg.DisableInitialFetch,
		DisableBackfill:     cfg.DisableBackfill,
		Logger:              logger,
	})
	if err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("start rill core: %w", err)
	}

	httpSrv := &http.Server{
		Addr:              ln.Addr().String(),
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("embedded http server stopped", "err", err)
		}
	}()

	return &Server{
		app:        app,
		httpServer: httpSrv,
		baseURL:    "http://" + ln.Addr().String(),
		dataDir:    dataDir,
		cacheDir:   cacheDir,
	}, nil
}

// BaseURL returns the loopback HTTP base URL (for example http://127.0.0.1:51234).
func (s *Server) BaseURL() string {
	if s == nil {
		return ""
	}
	return s.baseURL
}

// DataDir returns the resolved persistent SQLite data directory.
func (s *Server) DataDir() string {
	if s == nil {
		return ""
	}
	return s.dataDir
}

// CacheDir returns the resolved media cache directory.
func (s *Server) CacheDir() string {
	if s == nil {
		return ""
	}
	return s.cacheDir
}

// Handler returns the underlying HTTP handler.
func (s *Server) Handler() http.Handler {
	if s == nil || s.app == nil {
		return nil
	}
	return s.app.Handler()
}

// Close gracefully shuts down the HTTP server and closes the underlying SQLite store.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	var shutdownErr error
	s.closeOnce.Do(func() {
		if s.httpServer != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := s.httpServer.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				shutdownErr = err
			}
		}
		if s.app != nil {
			s.app.Close()
		}
	})
	return shutdownErr
}
