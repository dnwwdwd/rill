package embedded

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartAndCloseStandaloneServer(t *testing.T) {
	tmp := t.TempDir()
	srv, err := Start(context.Background(), Config{
		DataDir:             filepath.Join(tmp, "data"),
		CacheDir:            filepath.Join(tmp, "cache"),
		DisableScheduler:    true,
		DisableInitialFetch: true,
		DisableBackfill:     true,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		if err := srv.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}()

	if !strings.HasPrefix(srv.BaseURL(), "http://127.0.0.1:") {
		t.Fatalf("unexpected BaseURL: %q", srv.BaseURL())
	}

	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Get(srv.BaseURL() + "/api/v1/auth/config")
	if err != nil {
		t.Fatalf("GET auth/config: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("auth/config status = %d", resp.StatusCode)
	}
	var authCfg struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&authCfg); err != nil || authCfg.Mode != "local" {
		t.Fatalf("unexpected auth config: %+v (%v)", authCfg, err)
	}

	// Verify state-changing endpoint works without OIDC login or CSRF tokens.
	createResp, err := client.Post(srv.BaseURL()+"/api/v1/folders", "application/json", bytes.NewBufferString(`{"name":"Standalone"}`))
	if err != nil {
		t.Fatalf("POST folders: %v", err)
	}
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST folders status = %d", createResp.StatusCode)
	}

	// Idempotent Close.
	if err := srv.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}
