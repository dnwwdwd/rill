package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"rill/internal/wechat"
)

// setupWechatCreateTest enables WeChat + stores a WeRead cookie so
// POST /api/v1/wechat/sources can create a source without network fetches.
func setupWechatCreateTest(t *testing.T) (*App, *testClient) {
	t.Helper()
	app, client := newTestApp(t, false)
	client = client.login()
	ctx := context.Background()
	settings, err := app.loadInternalSettings(ctx)
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	settings.Wechat.Enabled = true
	if err := app.saveInternalSettings(ctx, settings); err != nil {
		t.Fatalf("enable wechat: %v", err)
	}
	if err := app.saveWereadCookie(ctx, "wr_vid=test; wr_skey=test"); err != nil {
		t.Fatalf("save weread cookie: %v", err)
	}
	return app, client
}

func createWechatSourceViaAPI(t *testing.T, client *testClient, account, name string, extra map[string]any) Source {
	t.Helper()
	body := map[string]any{"account": account, "name": name}
	for key, value := range extra {
		body[key] = value
	}
	var source Source
	client.decode(http.MethodPost, "/api/v1/wechat/sources", body, true, http.StatusCreated, &source)
	return source
}

func TestWechatCreateSourceAcceptsRefreshSeconds(t *testing.T) {
	_, client := setupWechatCreateTest(t)

	source := createWechatSourceViaAPI(t, client, "{{SECRET_biz3600}}", "半小时号", map[string]any{"refresh_seconds": 3600})
	if source.RefreshSeconds != 3600 {
		t.Fatalf("refresh_seconds = %d, want 3600", source.RefreshSeconds)
	}

	// WeRead needs aggressive rate limiting: values below 1800 are clamped.
	clamped := createWechatSourceViaAPI(t, client, "{{SECRET_bizclamp}}", "钳位号", map[string]any{"refresh_seconds": 900})
	if clamped.RefreshSeconds != 1800 {
		t.Fatalf("refresh_seconds below floor = %d, want 1800", clamped.RefreshSeconds)
	}

	// Default stays at 1800 when the field is omitted.
	defaulted := createWechatSourceViaAPI(t, client, "{{SECRET_bizdefault}}", "默认号", nil)
	if defaulted.RefreshSeconds != 1800 {
		t.Fatalf("default refresh_seconds = %d, want 1800", defaulted.RefreshSeconds)
	}

	// Out-of-range values are rejected by createSourceRow.
	response, data := client.request(http.MethodPost, "/api/v1/wechat/sources", map[string]any{
		"account":         "{{SECRET_bizoverflow}}",
		"name":            "越界号",
		"refresh_seconds": 604801,
	}, true)
	if response.StatusCode != http.StatusBadRequest || errorCode(t, data) != "invalid_source" {
		t.Fatalf("out-of-range refresh: %d %s", response.StatusCode, data)
	}
}

func TestWechatCreateSourceAcceptsRetentionAndNote(t *testing.T) {
	_, client := setupWechatCreateTest(t)

	source := createWechatSourceViaAPI(t, client, "{{SECRET_bizretention}}", "保留号", map[string]any{
		"retention_days":      30,
		"retention_max_items": 200,
		"note":                "只看近一个月",
	})
	if source.RetentionDays != 30 || source.RetentionMaxItems != 200 {
		t.Fatalf("retention not applied: days=%d max=%d", source.RetentionDays, source.RetentionMaxItems)
	}
	if source.Note == nil || *source.Note != "只看近一个月" {
		t.Fatalf("note not applied: %v", source.Note)
	}

	response, data := client.request(http.MethodPost, "/api/v1/wechat/sources", map[string]any{
		"account":        "{{SECRET_bizbadretention}}",
		"name":           "超限号",
		"retention_days": 9999,
	}, true)
	if response.StatusCode != http.StatusBadRequest || errorCode(t, data) != "invalid_retention" {
		t.Fatalf("invalid retention: %d %s", response.StatusCode, data)
	}
}

// Creating a source must not require the public MP page at all.
func TestWechatCreateSourceDoesNotFetchPublicPage(t *testing.T) {
	oldMP := wechat.MPBaseURL
	wechat.MPBaseURL = "http://127.0.0.1:1"
	t.Cleanup(func() { wechat.MPBaseURL = oldMP })

	_, client := setupWechatCreateTest(t)
	source := createWechatSourceViaAPI(t, client, "{{SECRET_biznopage}}", "无页面号", nil)
	if !strings.HasPrefix(source.FeedURL, "wechat://") {
		t.Fatalf("created source feed url = %q", source.FeedURL)
	}
}
