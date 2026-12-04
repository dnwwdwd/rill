package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSaveRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load missing config: %v", err)
	}
	if cfg.ServerURL != DefaultServerURL {
		t.Fatalf("expected default server %q, got %q", DefaultServerURL, cfg.ServerURL)
	}
	if !cfg.MergeDuplicatesEnabled() {
		t.Fatal("expected merge duplicates enabled by default")
	}
	if !strings.Contains(cfg.EffectiveDataDir(), "rill-desktop") {
		t.Fatalf("expected default data dir inside rill-desktop, got %q", cfg.EffectiveDataDir())
	}
	if !strings.Contains(cfg.EffectiveCacheDir(), "rill-desktop") {
		t.Fatalf("expected default cache dir inside rill-desktop, got %q", cfg.EffectiveCacheDir())
	}

	cfg.ServerURL = " http://127.0.0.1:8080/ "
	cfg.DataDir = filepath.Join(dir, "data")
	cfg.CacheDir = filepath.Join(dir, "cache")
	cfg.DemoMode = true
	cfg.SidebarWidth = 260
	cfg.ListWidth = 410
	cfg.SetMergeDuplicates(false)
	cfg.CollapsedFolders = []int64{2, 5}
	cfg.ViewPositions["inbox"] = ViewPosition{ScrollOffset: 320, AnchorID: 42}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save config: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if loaded.ServerURL != "http://127.0.0.1:8080" {
		t.Fatalf("expected normalized server URL, got %q", loaded.ServerURL)
	}
	if loaded.EffectiveDataDir() != cfg.DataDir || loaded.EffectiveCacheDir() != cfg.CacheDir {
		t.Fatalf("expected custom data/cache dirs, got %q / %q", loaded.EffectiveDataDir(), loaded.EffectiveCacheDir())
	}
	if !loaded.DemoMode || loaded.SidebarWidth != 260 || loaded.ListWidth != 410 {
		t.Fatalf("unexpected loaded values: %+v", loaded)
	}
	if loaded.MergeDuplicatesEnabled() {
		t.Fatal("expected merge duplicates false after reload")
	}
	if loaded.ViewPositions["inbox"].AnchorID != 42 {
		t.Fatalf("expected view position anchor 42, got %+v", loaded.ViewPositions["inbox"])
	}
}
