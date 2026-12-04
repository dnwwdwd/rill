package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestHTTPClientSessionCSRFAndStreaming(t *testing.T) {
	var unauthorizedCount atomic.Int32
	var gotCSRF string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/auth/csrf":
			c, err := r.Cookie("rill_session")
			if err != nil || c.Value != "sess-123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"csrf_token": "csrf-xyz"})
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/items/10/state":
			gotCSRF = r.Header.Get("X-CSRF-Token")
			_ = json.NewEncoder(w).Encode(ItemSummary{ID: 10, SourceID: 1, Title: "Test"})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/items/10/summary/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"type\":\"delta\",\"text\":\"hello \"}\n\ndata: {\"type\":\"done\",\"summary\":{\"model\":\"m\",\"points\":[\"p1\"]}}\n\n"))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/items":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"请先登录"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, err := NewHTTPClient(srv.URL, func() { unauthorizedCount.Add(1) })
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}

	ctx := context.Background()
	sess, err := client.GetSession(ctx)
	if err != nil || sess.Authenticated {
		t.Fatalf("expected unauthenticated before cookie, got %+v err=%v", sess, err)
	}

	if err := client.SetCookies([]*http.Cookie{{Name: "rill_session", Value: "sess-123", Path: "/"}}); err != nil {
		t.Fatalf("SetCookies: %v", err)
	}
	sess, err = client.GetSession(ctx)
	if err != nil || !sess.Authenticated || sess.CSRFToken != "csrf-xyz" {
		t.Fatalf("expected authenticated session with csrf, got %+v err=%v", sess, err)
	}

	read := true
	if _, err := client.PatchItemState(ctx, 10, ItemStatePatch{Read: &read}); err != nil {
		t.Fatalf("PatchItemState: %v", err)
	}
	if gotCSRF != "csrf-xyz" {
		t.Fatalf("expected X-CSRF-Token csrf-xyz, got %q", gotCSRF)
	}

	var events []SummaryStreamEvent
	if err := client.StreamSummary(ctx, 10, func(ev SummaryStreamEvent) { events = append(events, ev) }); err != nil {
		t.Fatalf("StreamSummary: %v", err)
	}
	if len(events) != 2 || events[0].Text != "hello " || events[1].Summary == nil || events[1].Summary.Points[0] != "p1" {
		t.Fatalf("unexpected stream events: %+v", events)
	}

	if _, err := client.GetItems(ctx, ItemQuery{}); err == nil {
		t.Fatal("expected 401 error on GetItems")
	}
	if unauthorizedCount.Load() != 1 {
		t.Fatalf("expected unauthorized callback once, got %d", unauthorizedCount.Load())
	}
}

func TestMockClientLifecycle(t *testing.T) {
	ctx := context.Background()
	m := NewMockClient()

	page, err := m.GetItems(ctx, ItemQuery{Unread: true})
	if err != nil {
		t.Fatalf("GetItems: %v", err)
	}
	if len(page.Items) == 0 {
		t.Fatal("expected seeded unread items")
	}
	firstID := page.Items[0].ID

	read := true
	if _, err := m.PatchItemState(ctx, firstID, ItemStatePatch{Read: &read}); err != nil {
		t.Fatalf("PatchItemState: %v", err)
	}
	stats, err := m.GetReaderStats(ctx)
	if err != nil || stats.Unread != len(page.Items)-1 {
		t.Fatalf("unexpected stats after mark read: %+v err=%v", stats, err)
	}

	if err := m.StreamSummary(ctx, firstID, nil); err != nil {
		t.Fatalf("StreamSummary: %v", err)
	}
	detail, err := m.GetItem(ctx, firstID)
	if err != nil || detail.Summary == nil {
		t.Fatalf("expected summary persisted on mock item: %+v err=%v", detail, err)
	}

	// Verify WeRead QR PNG + status progression
	qr, err := m.ScanWeRead(ctx)
	if err != nil || !strings.HasPrefix(qr.QRCode, "data:image/png;base64,") {
		t.Fatalf("expected real PNG data URI from ScanWeRead, got %+v err=%v", qr, err)
	}
	for i := 0; i < 3; i++ {
		st, stErr := m.WeReadScanStatus(ctx)
		if stErr != nil {
			t.Fatalf("WeReadScanStatus step %d: %v", i, stErr)
		}
		if i == 2 && st.State != "done" {
			t.Fatalf("expected done on 3rd poll, got %+v", st)
		}
	}

	// Verify channel, digest, filter CRUD on MockClient
	chID, err := m.CreateChannel(ctx, PushChannelInput{Name: "Test Hook", Kind: "generic_webhook", URL: "https://example.com/hook", Enabled: true})
	if err != nil || chID == 0 {
		t.Fatalf("CreateChannel: id=%d err=%v", chID, err)
	}
	if err := m.TestChannel(ctx, chID); err != nil {
		t.Fatalf("TestChannel: %v", err)
	}
	ruleID, err := m.CreateFilterRule(ctx, FilterRuleInput{Name: "Ads", Pattern: "promo", MatchField: "title", Action: "hide"})
	if err != nil || ruleID == 0 {
		t.Fatalf("CreateFilterRule: id=%d err=%v", ruleID, err)
	}
	if n, err := m.ApplyFilterRule(ctx, ruleID); err != nil || n == 0 {
		t.Fatalf("ApplyFilterRule: n=%d err=%v", n, err)
	}
}
