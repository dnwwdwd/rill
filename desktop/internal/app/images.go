package app

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"rill-desktop/internal/reader"

	"github.com/egoist/mygo/ui"
)

type imageEntry struct {
	src     ui.ImageSource
	loading bool
	failed  bool
}

// ImageStore asynchronously decodes and caches ui.ImageSource values for source
// icons, article covers, and lightbox previews.
type ImageStore struct {
	mu         sync.Mutex
	entries    map[string]*imageEntry
	serverURL  string
	httpClient *http.Client
	invalidate func()
}

// NewImageStore creates a thread-safe image cache.
func NewImageStore(serverURL string, client *http.Client, invalidate func()) *ImageStore {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &ImageStore{
		entries:    map[string]*imageEntry{},
		serverURL:  strings.TrimRight(serverURL, "/"),
		httpClient: client,
		invalidate: invalidate,
	}
}

// SetServerURL updates the base server URL and clears non-data cached entries.
func (s *ImageStore) SetServerURL(serverURL string, client *http.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serverURL = strings.TrimRight(serverURL, "/")
	if client != nil {
		s.httpClient = client
	}
	for k := range s.entries {
		if !strings.HasPrefix(k, "data:") {
			delete(s.entries, k)
		}
	}
}

// Get returns a cached ImageSource if already decoded, or schedules async fetch/decode.
func (s *ImageStore) Get(rawURL string) ui.ImageSource {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}

	s.mu.Lock()
	if ent, ok := s.entries[rawURL]; ok {
		src := ent.src
		s.mu.Unlock()
		return src
	}

	// Decode inline data URIs synchronously once so SVG/bitmap demo assets appear immediately.
	if strings.HasPrefix(rawURL, "data:") {
		data, err := decodeDataURI(rawURL)
		ent := &imageEntry{failed: err != nil}
		if err == nil {
			if src, decErr := ui.DecodeImage(data); decErr == nil {
				ent.src = src
			} else {
				ent.failed = true
			}
		}
		s.entries[rawURL] = ent
		src := ent.src
		s.mu.Unlock()
		return src
	}

	resolved := reader.ResolveMediaURL(rawURL, s.serverURL)
	if resolved == "" {
		s.mu.Unlock()
		return nil
	}

	ent := &imageEntry{loading: true}
	s.entries[rawURL] = ent
	client := s.httpClient
	inv := s.invalidate
	s.mu.Unlock()

	go func() {
		req, err := http.NewRequest(http.MethodGet, resolved, nil)
		if err != nil {
			s.markFailed(rawURL)
			return
		}
		req.Header.Set("User-Agent", "Rill-Desktop/1.0")
		resp, err := client.Do(req)
		if err != nil {
			s.markFailed(rawURL)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			s.markFailed(rawURL)
			return
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			s.markFailed(rawURL)
			return
		}
		src, err := ui.DecodeImage(body)
		if err != nil {
			s.markFailed(rawURL)
			return
		}
		s.mu.Lock()
		if cur, ok := s.entries[rawURL]; ok {
			cur.src = src
			cur.loading = false
			cur.failed = false
		}
		s.mu.Unlock()
		if inv != nil {
			inv()
		}
	}()

	return nil
}

func (s *ImageStore) markFailed(key string) {
	s.mu.Lock()
	if ent, ok := s.entries[key]; ok {
		ent.loading = false
		ent.failed = true
	}
	s.mu.Unlock()
}

func decodeDataURI(raw string) ([]byte, error) {
	comma := strings.IndexByte(raw, ',')
	if comma < 0 {
		return nil, io.ErrUnexpectedEOF
	}
	meta := raw[5:comma]
	payload := raw[comma+1:]
	if strings.Contains(meta, ";base64") {
		return base64.StdEncoding.DecodeString(payload)
	}
	unescaped, err := url.PathUnescape(payload)
	if err != nil {
		return []byte(payload), nil
	}
	return []byte(unescaped), nil
}
