package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// mismatchAIServer deliberately returns one paragraph fewer for every JSON
// translation request, and zero paragraphs for a single segment. That forces
// the resilient translator to split batches and finally use the plain-text
// fallback instead of failing the whole translation.
func mismatchAIServer(t *testing.T) (*httptest.Server, *int64) {
	t.Helper()
	var calls int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var request struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		atomic.AddInt64(&calls, 1)
		all := ""
		for _, message := range request.Messages {
			all += message.Content + "\n"
		}
		content := ""
		if strings.Contains(all, "严格 JSON") {
			title, segments := extractTestTranslation(all)
			count := len(segments)
			if count > 1 {
				count--
			} else {
				count = 0
			}
			translated := make([]string, count)
			for index := range translated {
				translated[index] = fmt.Sprintf("JSON译文%d", index+1)
			}
			result := map[string]any{"paragraphs": translated}
			if title != "" {
				result["title"] = "JSON标题"
			}
			data, _ := json.Marshal(result)
			content = string(data)
		} else if strings.Contains(all, "把下面的标题翻译为") {
			content = "纯文本标题"
		} else {
			content = "纯文本:" + untrustedContent(all)
		}
		response := map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
			"usage":   map[string]any{"total_tokens": 7},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

func untrustedContent(value string) string {
	const begin = "<<<BEGIN_UNTRUSTED_CONTENT>>>"
	const end = "<<<END_UNTRUSTED_CONTENT>>>"
	start := strings.Index(value, begin)
	stop := strings.LastIndex(value, end)
	if start < 0 || stop <= start {
		return ""
	}
	return strings.TrimSpace(value[start+len(begin) : stop])
}

func TestTranslateBatchResilientSplitsOnParagraphMismatch(t *testing.T) {
	server, calls := mismatchAIServer(t)
	runtime := &aiRuntime{
		settings: internalSettings{AI: internalAISettings{
			BaseURL: server.URL,
			Model:   "fake-model",
		}},
		key: "sk-test",
	}
	segments := []string{"one", "two", "three", "four"}
	result, tokens, apiErr := (&App{}).translateBatchResilient(context.Background(), runtime, "zh-CN", "Original title", segments, true)
	if apiErr != nil {
		t.Fatalf("translation failed: %+v", apiErr)
	}
	if len(result.Paragraphs) != len(segments) {
		t.Fatalf("paragraphs: %+v", result.Paragraphs)
	}
	for index, text := range result.Paragraphs {
		if text != "纯文本:"+segments[index] {
			t.Fatalf("paragraph %d = %q", index, text)
		}
	}
	if result.Title != "纯文本标题" {
		t.Fatalf("title = %q", result.Title)
	}
	if tokens <= 0 {
		t.Fatalf("tokens = %d", tokens)
	}
	if *calls <= int64(len(segments)) {
		t.Fatalf("expected retries/splits, calls = %d", *calls)
	}
}

func TestTranslationStreamRecoversFromParagraphMismatch(t *testing.T) {
	app, client := newTestApp(t, true)
	client.login()
	_, _, itemID := seedItem(t, app, "翻译多段")
	paragraphs := []string{"alpha one", "bravo two", "charlie three", "delta four", "echo five"}
	htmlParts := make([]string, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		htmlParts = append(htmlParts, "<p>"+paragraph+"</p>")
	}
	if _, err := app.db.Exec(`
		UPDATE items SET title = 'Original title', content_html = ?, content_text = ? WHERE id = ?`,
		strings.Join(htmlParts, ""), strings.Join(paragraphs, " "), itemID); err != nil {
		t.Fatal(err)
	}

	aiServer, _ := mismatchAIServer(t)
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"ai": map[string]any{
			"enabled":     true,
			"base_url":    aiServer.URL,
			"model":       "fake-model",
			"api_key":     "sk-FAKE-AI-KEY",
			"target_lang": "zh-CN",
		},
	}, true, http.StatusOK, nil)

	response, data := client.request(http.MethodPost, "/api/v1/items/"+itoa(itemID)+"/translation/stream", nil, true)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", response.StatusCode, data)
	}
	body := string(data)
	if strings.Contains(body, `"type":"error"`) {
		t.Fatalf("translation stream reported error: %s", body)
	}
	if !strings.Contains(body, `"type":"segment"`) || !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("translation stream incomplete: %s", body)
	}
	for _, paragraph := range paragraphs {
		if !strings.Contains(body, "纯文本:"+paragraph) {
			t.Fatalf("missing fallback translation for %q: %s", paragraph, body)
		}
	}

	var detail ItemDetail
	client.decode(http.MethodGet, "/api/v1/items/"+itoa(itemID), nil, false, http.StatusOK, &detail)
	if detail.Translation == nil || detail.Translation.Title != "纯文本标题" {
		t.Fatalf("translation not saved: %+v", detail.Translation)
	}
	for _, paragraph := range paragraphs {
		if !strings.Contains(detail.Translation.ContentHTML, "纯文本:"+paragraph) {
			t.Fatalf("saved translation missing %q: %s", paragraph, detail.Translation.ContentHTML)
		}
	}
}
