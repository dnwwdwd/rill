package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DefaultServerURL is empty in standalone mode because the embedded local server
// binds an ephemeral loopback port on startup.
const DefaultServerURL = ""

// ViewPosition remembers scroll and top-item anchor state per reader view.
type ViewPosition struct {
	ScrollOffset float32 `json:"scroll_offset"`
	AnchorID     int64   `json:"anchor_id,omitempty"`
}

// Config holds locally persisted desktop preferences, storage paths, and layout state.
type Config struct {
	ServerURL         string                  `json:"server_url,omitempty"`
	DataDir           string                  `json:"data_dir,omitempty"`
	CacheDir          string                  `json:"cache_dir,omitempty"`
	DemoMode          bool                    `json:"demo_mode"`
	ThemeOverride     string                  `json:"theme_override,omitempty"`
	AccentOverride    string                  `json:"accent_override,omitempty"`
	SidebarWidth      float32                 `json:"sidebar_width,omitempty"`
	ListWidth         float32                 `json:"list_width,omitempty"`
	SidebarCollapsed  bool                    `json:"sidebar_collapsed,omitempty"`
	CollapsedFolders  []int64                 `json:"collapsed_folders,omitempty"`
	MergeDuplicates   *bool                   `json:"merge_duplicates,omitempty"`
	LastFilterType    string                  `json:"last_filter_type,omitempty"`
	LastFilterID      int64                   `json:"last_filter_id,omitempty"`
	LastReadFilter    string                  `json:"last_read_filter,omitempty"`
	LastItemID        int64                   `json:"last_item_id,omitempty"`
	ViewPositions     map[string]ViewPosition `json:"view_positions,omitempty"`
	ArticlePositions  map[int64]float32       `json:"article_positions,omitempty"`
}

// Default returns a baseline desktop configuration with sensible layout widths.
func Default() Config {
	merge := true
	return Config{
		ServerURL:        DefaultServerURL,
		SidebarWidth:     240,
		ListWidth:        380,
		MergeDuplicates:  &merge,
		LastFilterType:   "inbox",
		LastReadFilter:   "all",
		ViewPositions:    map[string]ViewPosition{},
		ArticlePositions: map[int64]float32{},
	}
}

// DefaultDataDir returns the cross-platform per-user directory for persistent Rill SQLite data.
func DefaultDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "rill-desktop", "data")
}

// DefaultCacheDir returns the cross-platform per-user directory for local media caches.
func DefaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "rill-desktop", "cache", "media")
}

// EffectiveDataDir returns the configured DataDir or falls back to DefaultDataDir().
func (c Config) EffectiveDataDir() string {
	if s := strings.TrimSpace(c.DataDir); s != "" {
		return s
	}
	return DefaultDataDir()
}

// EffectiveCacheDir returns the configured CacheDir or falls back to DefaultCacheDir().
func (c Config) EffectiveCacheDir() string {
	if s := strings.TrimSpace(c.CacheDir); s != "" {
		return s
	}
	return DefaultCacheDir()
}

// MergeDuplicatesEnabled returns whether duplicate-title merging is active.
func (c Config) MergeDuplicatesEnabled() bool {
	if c.MergeDuplicates == nil {
		return true
	}
	return *c.MergeDuplicates
}

// SetMergeDuplicates sets duplicate-title merging preference.
func (c *Config) SetMergeDuplicates(v bool) {
	c.MergeDuplicates = &v
}

// NormalizeServerURL trims whitespace and trailing slashes from a server URL.
func NormalizeServerURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimRight(trimmed, "/")
	return trimmed
}

// Load reads Config from path, returning Default() when the file does not exist.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	if cfg.ServerURL != "" {
		cfg.ServerURL = NormalizeServerURL(cfg.ServerURL)
	}
	if cfg.SidebarWidth <= 0 {
		cfg.SidebarWidth = 240
	}
	if cfg.ListWidth <= 0 {
		cfg.ListWidth = 380
	}
	if cfg.ViewPositions == nil {
		cfg.ViewPositions = map[string]ViewPosition{}
	}
	if cfg.ArticlePositions == nil {
		cfg.ArticlePositions = map[int64]float32{}
	}
	return cfg, nil
}

// Save atomically persists Config to path with 0600 permissions.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	cfg.ServerURL = NormalizeServerURL(cfg.ServerURL)
	// Bound stored view and article positions so config stays compact.
	if len(cfg.ViewPositions) > 40 {
		trimmed := make(map[string]ViewPosition, 40)
		for k, v := range cfg.ViewPositions {
			trimmed[k] = v
			if len(trimmed) >= 40 {
				break
			}
		}
		cfg.ViewPositions = trimmed
	}
	if len(cfg.ArticlePositions) > 100 {
		trimmed := make(map[int64]float32, 100)
		for k, v := range cfg.ArticlePositions {
			trimmed[k] = v
			if len(trimmed) >= 100 {
				break
			}
		}
		cfg.ArticlePositions = trimmed
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
