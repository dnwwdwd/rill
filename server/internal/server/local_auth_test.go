package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rill/internal/config"
)

func TestDisableAuthLocalMode(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{
		Listen:            "127.0.0.1:0",
		DataDir:           dir + "/data",
		CacheDir:          dir + "/cache",
		CookieSecure:      false,
		SessionTTL:        time.Hour,
		LogLevel:          "error",
		MediaMaxBytes:     2 << 30,
		OutboundUserAgent: "Rill/local-test",
	}
	app, err := NewWithOptions(context.Background(), cfg, Options{
		DisableAuth:         true,
		DisableScheduler:    true,
		DisableBackfill:     true,
		DisableInitialFetch: true,
		Logger:              slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("NewWithOptions: %v", err)
	}
	defer app.Close()

	srv := httptest.NewServer(app.Handler())
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &testClient{t: t, app: app, base: srv.URL, http: &http.Client{Jar: jar}}

	resp, data := client.raw(http.MethodGet, "/api/v1/auth/config", nil, "", "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"mode":"local"`) {
		t.Fatalf("auth config = %d %s; want mode=local", resp.StatusCode, data)
	}

	resp, data = client.request(http.MethodGet, "/api/v1/auth/csrf", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("csrf = %d %s", resp.StatusCode, data)
	}
	var csrfBody struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(data, &csrfBody); err != nil || csrfBody.CSRF == "" {
		t.Fatalf("invalid csrf response: %s (%v)", data, err)
	}

	// State-changing calls work without cookies or CSRF header in DisableAuth mode.
	var folder Folder
	client.decode(http.MethodPost, "/api/v1/folders", map[string]any{"name": "Local Tech"}, false, http.StatusCreated, &folder)
	if folder.ID == 0 || folder.Name != "Local Tech" {
		t.Fatalf("unexpected folder: %+v", folder)
	}

	// Settings GET and PATCH work using the synthetic local session.
	resp, data = client.request(http.MethodGet, "/api/v1/settings", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get settings = %d %s", resp.StatusCode, data)
	}
	resp, data = client.request(http.MethodPatch, "/api/v1/settings", map[string]any{
		"reader": map[string]any{"font_size": 18},
	}, false)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"font_size":18`) {
		t.Fatalf("patch settings = %d %s", resp.StatusCode, data)
	}

	// Logout stays a benign 204 no-op in local mode.
	resp, _ = client.request(http.MethodPost, "/api/v1/auth/logout", nil, false)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d; want 204", resp.StatusCode)
	}
}
