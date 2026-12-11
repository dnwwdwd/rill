package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client defines all Rill backend operations used by the desktop application.
type Client interface {
	BaseURL() string
	IsDemo() bool
	SetCookies(cookies []*http.Cookie) error
	GetPublicHealth(ctx context.Context) (PublicHealth, error)
	GetAuthConfig(ctx context.Context) (AuthConfig, error)
	GetSession(ctx context.Context) (SessionResponse, error)
	Logout(ctx context.Context) error

	GetFolders(ctx context.Context) ([]Folder, error)
	CreateFolder(ctx context.Context, name string, parentID *int64) (Folder, error)
	UpdateFolder(ctx context.Context, id int64, name string, parentID *int64, sort *int) (Folder, error)
	DeleteFolder(ctx context.Context, id int64) error
	ExportOPML(ctx context.Context, folderID *int64) (string, error)
	ImportOPML(ctx context.Context, filename string, data []byte, folderID *int64) (OpmlImportResult, error)

	GetSources(ctx context.Context) ([]Source, error)
	GetSourceHealth(ctx context.Context, id int64) (SourceHealth, error)
	RefreshSource(ctx context.Context, id int64) (Source, error)
	SwitchSourceFallback(ctx context.Context, id int64) (Source, error)
	UpdateSource(ctx context.Context, id int64, patch SourcePatch) (Source, error)
	CreateSource(ctx context.Context, input SourceInput) (Source, error)
	DeleteSource(ctx context.Context, id int64) error
	DiscoverFeed(ctx context.Context, rawURL string) ([]FeedCandidate, error)
	ResolveSource(ctx context.Context, input string) ([]ResolveCandidate, error)
	SearchCreators(ctx context.Context, query string, platforms []string) (CreatorSearchResponse, error)
	CreateSources(ctx context.Context, inputs []SourceInput) (SourceBatchCreateResponse, error)
	BatchUpdateSources(ctx context.Context, ids []int64, folderID *int64, enabled *bool) error
	BatchDeleteSources(ctx context.Context, ids []int64) error
	FetchSourceIcon(ctx context.Context, id int64) ([]byte, error)

	GetItems(ctx context.Context, q ItemQuery) (ItemPage, error)
	GetReaderStats(ctx context.Context) (ReaderStats, error)
	GetItem(ctx context.Context, id int64) (ItemDetail, error)
	GetItemMarkdown(ctx context.Context, id int64) (string, error)
	FetchItemFullText(ctx context.Context, id int64) (ItemDetail, error)
	PatchItemState(ctx context.Context, id int64, patch ItemStatePatch) (ItemSummary, error)
	BatchItemState(ctx context.Context, ids []int64, patch ItemStatePatch) (BatchStateResponse, error)
	MarkAllRead(ctx context.Context, target MarkAllReadTarget) (BatchStateResponse, error)
	SetItemEmailImages(ctx context.Context, id int64, allowed bool) error
	CreateItemNote(ctx context.Context, id int64, input ItemNoteInput) (ItemNote, error)
	DeleteItemNote(ctx context.Context, id int64, noteID int64) error
	SavePodcastProgress(ctx context.Context, id int64, posSec, durSec float64) error
	StreamSummary(ctx context.Context, itemID int64, onEvent func(SummaryStreamEvent)) error
	StreamTranslation(ctx context.Context, itemID int64, force bool, onEvent func(TranslationStreamEvent)) error

	GetSettings(ctx context.Context) (Settings, error)
	PatchSettings(ctx context.Context, patch map[string]any) (Settings, error)
	TestAI(ctx context.Context) (AITestResponse, error)
	TestEmail(ctx context.Context, input EmailTestInput) (EmailTestResponse, error)
	RevealGlobalFeedToken(ctx context.Context) (string, error)
	ResetGlobalFeedToken(ctx context.Context) (string, error)
	BackupNow(ctx context.Context) (BackupSettings, error)
	DownloadBackup(ctx context.Context) ([]byte, string, error)
	RestoreBackup(ctx context.Context, filename string, data []byte) error

	ScanWeRead(ctx context.Context) (WechatQRCode, error)
	WeReadScanStatus(ctx context.Context) (WeReadScanStatus, error)
	WechatResolveArticle(ctx context.Context, rawURL string) (WechatAccount, error)
	CreateWechatSource(ctx context.Context, account, name, avatar string, folderID *int64, opts ...CreateWechatOptions) (Source, error)

	GetChannels(ctx context.Context) ([]PushChannel, error)
	CreateChannel(ctx context.Context, input PushChannelInput) (int64, error)
	UpdateChannel(ctx context.Context, id int64, input PushChannelInput) error
	DeleteChannel(ctx context.Context, id int64) error
	TestChannel(ctx context.Context, id int64) error
	GetDigestRules(ctx context.Context) ([]DigestRule, error)
	CreateDigestRule(ctx context.Context, input DigestRuleInput) (int64, error)
	UpdateDigestRule(ctx context.Context, id int64, input DigestRuleInput) error
	DeleteDigestRule(ctx context.Context, id int64) error
	GetDigestReports(ctx context.Context, limit int) ([]DigestReport, error)
	RunDigestRule(ctx context.Context, id int64) (DigestReport, error)
	PushDigestReport(ctx context.Context, id int64) (string, error)
	GetFilterRules(ctx context.Context) ([]FilterRule, error)
	CreateFilterRule(ctx context.Context, input FilterRuleInput) (int64, error)
	UpdateFilterRule(ctx context.Context, id int64, input FilterRuleInput) error
	DeleteFilterRule(ctx context.Context, id int64) error
	ApplyFilterRule(ctx context.Context, id int64) (int, error)
	GetMCPTokens(ctx context.Context) ([]MCPToken, error)
	CreateMCPToken(ctx context.Context, name string) (MCPTokenCreated, error)
	UpdateMCPToken(ctx context.Context, id int64, patch map[string]any) error
	DeleteMCPToken(ctx context.Context, id int64) error
}

// HTTPClient talks to a real Rill Go server over /api/v1 using session cookies and CSRF tokens.
type HTTPClient struct {
	baseURL        string
	parsedBase     *url.URL
	http           *http.Client
	streamHTTP     *http.Client
	mu             sync.RWMutex
	csrfToken      string
	onUnauthorized func()
}

// NewHTTPClient constructs an HTTP client bound to baseURL (for example https://rill.burgercat.heiyu.space).
func NewHTTPClient(baseURL string, onUnauthorized func()) (*HTTPClient, error) {
	clean := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if clean == "" {
		return nil, errors.New("server URL is required")
	}
	u, err := url.Parse(clean)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid server URL: %q", baseURL)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &HTTPClient{
		baseURL:        clean,
		parsedBase:     u,
		http:           &http.Client{Timeout: 25 * time.Second, Jar: jar},
		streamHTTP:     &http.Client{Timeout: 180 * time.Second, Jar: jar},
		onUnauthorized: onUnauthorized,
	}, nil
}

func (c *HTTPClient) BaseURL() string     { return c.baseURL }
func (c *HTTPClient) IsDemo() bool        { return false }
func (c *HTTPClient) HTTP() *http.Client  { return c.http }

// SetCookies imports session cookies (such as rill_session from an OIDC WebView) into the HTTP cookie jar.
func (c *HTTPClient) SetCookies(cookies []*http.Cookie) error {
	c.http.Jar.SetCookies(c.parsedBase, cookies)
	return nil
}

func (c *HTTPClient) setCSRF(token string) {
	c.mu.Lock()
	c.csrfToken = token
	c.mu.Unlock()
}

func (c *HTTPClient) getCSRF() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.csrfToken
}

func (c *HTTPClient) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+"/api/v1"+path, bodyReader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet && method != http.MethodHead {
		if csrf := c.getCSRF(); csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.parseError(resp, path != "/auth/logout")
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *HTTPClient) doText(ctx context.Context, method, fullPath string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+fullPath, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", c.parseError(resp, true)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(data), err
}

func (c *HTTPClient) parseError(resp *http.Response, notifyAuth bool) error {
	if resp.StatusCode == http.StatusUnauthorized && notifyAuth && c.onUnauthorized != nil {
		c.onUnauthorized()
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var env apiErrorEnvelope
	if json.Unmarshal(data, &env) == nil && (env.Error.Code != "" || env.Error.Message != "") {
		env.Error.Status = resp.StatusCode
		return &env.Error
	}
	return &Error{
		Status:  resp.StatusCode,
		Code:    fmt.Sprintf("http_%d", resp.StatusCode),
		Message: fmt.Sprintf("请求失败（%d）", resp.StatusCode),
	}
}

func (c *HTTPClient) GetPublicHealth(ctx context.Context) (PublicHealth, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/healthz", nil)
	if err != nil {
		return PublicHealth{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return PublicHealth{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return PublicHealth{}, c.parseError(resp, false)
	}
	var out PublicHealth
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

func (c *HTTPClient) GetAuthConfig(ctx context.Context) (AuthConfig, error) {
	var out AuthConfig
	err := c.doJSON(ctx, http.MethodGet, "/auth/config", nil, &out)
	return out, err
}

func (c *HTTPClient) GetSession(ctx context.Context) (SessionResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/auth/csrf", nil)
	if err != nil {
		return SessionResponse{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return SessionResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		c.setCSRF("")
		return SessionResponse{Authenticated: false}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SessionResponse{}, c.parseError(resp, false)
	}
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return SessionResponse{}, err
	}
	c.setCSRF(body.CSRFToken)
	return SessionResponse{Authenticated: true, CSRFToken: body.CSRFToken}, nil
}

func (c *HTTPClient) Logout(ctx context.Context) error {
	err := c.doJSON(ctx, http.MethodPost, "/auth/logout", nil, nil)
	c.setCSRF("")
	return err
}

func (c *HTTPClient) GetFolders(ctx context.Context) ([]Folder, error) {
	var out []Folder
	err := c.doJSON(ctx, http.MethodGet, "/folders", nil, &out)
	return out, err
}

func (c *HTTPClient) CreateFolder(ctx context.Context, name string, parentID *int64) (Folder, error) {
	var out Folder
	err := c.doJSON(ctx, http.MethodPost, "/folders", map[string]any{"name": name, "parent_id": parentID}, &out)
	return out, err
}

func (c *HTTPClient) UpdateFolder(ctx context.Context, id int64, name string, parentID *int64, sort *int) (Folder, error) {
	payload := map[string]any{"name": name, "parent_id": parentID}
	if sort != nil {
		payload["sort"] = *sort
	}
	var out Folder
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/folders/%d", id), payload, &out)
	return out, err
}

func (c *HTTPClient) DeleteFolder(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/folders/%d", id), nil, nil)
}

func (c *HTTPClient) ExportOPML(ctx context.Context, folderID *int64) (string, error) {
	path := "/api/v1/opml/export"
	if folderID != nil {
		path += fmt.Sprintf("?folder_id=%d", *folderID)
	}
	return c.doText(ctx, http.MethodGet, path)
}

func (c *HTTPClient) ImportOPML(ctx context.Context, filename string, data []byte, folderID *int64) (OpmlImportResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return OpmlImportResult{}, err
	}
	if _, err := fw.Write(data); err != nil {
		return OpmlImportResult{}, err
	}
	_ = mw.Close()

	path := c.baseURL + "/api/v1/opml/import"
	if folderID != nil {
		path += fmt.Sprintf("?folder_id=%d", *folderID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, path, &buf)
	if err != nil {
		return OpmlImportResult{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if csrf := c.getCSRF(); csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return OpmlImportResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return OpmlImportResult{}, c.parseError(resp, true)
	}
	var out OpmlImportResult
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

func (c *HTTPClient) GetSources(ctx context.Context) ([]Source, error) {
	var out []Source
	err := c.doJSON(ctx, http.MethodGet, "/sources", nil, &out)
	return out, err
}

func (c *HTTPClient) GetSourceHealth(ctx context.Context, id int64) (SourceHealth, error) {
	var out SourceHealth
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/sources/%d", id), nil, &out)
	return out, err
}

func (c *HTTPClient) RefreshSource(ctx context.Context, id int64) (Source, error) {
	var out Source
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/sources/%d/fetch", id), nil, &out)
	return out, err
}

func (c *HTTPClient) SwitchSourceFallback(ctx context.Context, id int64) (Source, error) {
	var out Source
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/sources/%d/fallback", id), nil, &out)
	return out, err
}

func (c *HTTPClient) UpdateSource(ctx context.Context, id int64, patch SourcePatch) (Source, error) {
	payload := map[string]any{}
	if patch.Name != nil {
		payload["name"] = *patch.Name
	}
	if patch.FeedURL != nil {
		payload["feed_url"] = *patch.FeedURL
	}
	if patch.HasFolderID {
		payload["folder_id"] = patch.FolderID
	}
	if patch.RefreshSeconds != nil {
		payload["refresh_seconds"] = *patch.RefreshSeconds
	}
	if patch.FallbackURL != nil {
		payload["fallback_url"] = *patch.FallbackURL
	}
	if patch.Enabled != nil {
		payload["enabled"] = *patch.Enabled
	}
	if patch.RetentionDays != nil {
		payload["retention_days"] = *patch.RetentionDays
	}
	if patch.RetentionMaxItems != nil {
		payload["retention_max_items"] = *patch.RetentionMaxItems
	}
	if patch.BackfillMode != nil {
		payload["backfill_mode"] = *patch.BackfillMode
	}
	if patch.FullText != nil {
		payload["full_text"] = *patch.FullText
	}
	if patch.WatchEnabled != nil {
		payload["watch_enabled"] = *patch.WatchEnabled
	}
	if patch.WatchMode != nil {
		payload["watch_mode"] = *patch.WatchMode
	}
	if patch.WatchAI != nil {
		payload["watch_ai"] = *patch.WatchAI
	}
	if patch.WatchChannelIDs != nil {
		payload["watch_channel_ids"] = patch.WatchChannelIDs
	}
	var out Source
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/sources/%d", id), payload, &out)
	return out, err
}

func (c *HTTPClient) CreateSource(ctx context.Context, input SourceInput) (Source, error) {
	var out Source
	err := c.doJSON(ctx, http.MethodPost, "/sources", input, &out)
	return out, err
}

func (c *HTTPClient) DeleteSource(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/sources/%d", id), nil, nil)
}

func (c *HTTPClient) DiscoverFeed(ctx context.Context, rawURL string) ([]FeedCandidate, error) {
	var out []FeedCandidate
	err := c.doJSON(ctx, http.MethodPost, "/sources/discover", map[string]string{"url": rawURL}, &out)
	return out, err
}

func (c *HTTPClient) ResolveSource(ctx context.Context, input string) ([]ResolveCandidate, error) {
	var res struct {
		Candidates []ResolveCandidate `json:"candidates"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/sources/resolve", map[string]string{"input": input}, &res)
	return res.Candidates, err
}

func (c *HTTPClient) SearchCreators(ctx context.Context, query string, platforms []string) (CreatorSearchResponse, error) {
	payload := map[string]any{"query": query}
	if len(platforms) > 0 {
		payload["platforms"] = platforms
	}
	var out CreatorSearchResponse
	err := c.doJSON(ctx, http.MethodPost, "/sources/search", payload, &out)
	return out, err
}

func (c *HTTPClient) CreateSources(ctx context.Context, inputs []SourceInput) (SourceBatchCreateResponse, error) {
	var out SourceBatchCreateResponse
	err := c.doJSON(ctx, http.MethodPost, "/sources/batch", map[string]any{"sources": inputs}, &out)
	return out, err
}

func (c *HTTPClient) BatchUpdateSources(ctx context.Context, ids []int64, folderID *int64, enabled *bool) error {
	payload := map[string]any{"ids": ids}
	if folderID != nil {
		payload["folder_id"] = *folderID
	}
	if enabled != nil {
		payload["enabled"] = *enabled
	}
	return c.doJSON(ctx, http.MethodPost, "/sources/batch-update", payload, nil)
}

func (c *HTTPClient) BatchDeleteSources(ctx context.Context, ids []int64) error {
	return c.doJSON(ctx, http.MethodPost, "/sources/batch-delete", map[string]any{"ids": ids}, nil)
}

func (c *HTTPClient) FetchSourceIcon(ctx context.Context, id int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/sources/%d/icon", c.baseURL, id), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, c.parseError(resp, false)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func buildItemQueryString(q ItemQuery) string {
	params := url.Values{}
	if q.FolderID > 0 {
		params.Set("folder_id", strconv.FormatInt(q.FolderID, 10))
	}
	if q.SourceID > 0 {
		params.Set("source_id", strconv.FormatInt(q.SourceID, 10))
	}
	if q.Unread {
		params.Set("unread", "1")
	}
	if q.Read {
		params.Set("read", "1")
	}
	if q.Starred {
		params.Set("starred", "1")
	}
	if q.Later {
		params.Set("later", "1")
	}
	if q.Notes {
		params.Set("notes", "1")
	}
	if q.Hidden {
		params.Set("hidden", "1")
	}
	if q.Q != "" {
		params.Set("q", q.Q)
	}
	if q.Cursor != "" {
		params.Set("cursor", q.Cursor)
	}
	if q.Sort != "" {
		params.Set("sort", q.Sort)
	}
	if q.Limit > 0 {
		params.Set("limit", strconv.Itoa(q.Limit))
	}
	encoded := params.Encode()
	if encoded == "" {
		return ""
	}
	return "?" + encoded
}

func (c *HTTPClient) GetItems(ctx context.Context, q ItemQuery) (ItemPage, error) {
	var out ItemPage
	err := c.doJSON(ctx, http.MethodGet, "/items"+buildItemQueryString(q), nil, &out)
	return out, err
}

func (c *HTTPClient) GetReaderStats(ctx context.Context) (ReaderStats, error) {
	var out ReaderStats
	err := c.doJSON(ctx, http.MethodGet, "/items/stats", nil, &out)
	return out, err
}

func (c *HTTPClient) GetItem(ctx context.Context, id int64) (ItemDetail, error) {
	var out ItemDetail
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/items/%d", id), nil, &out)
	return out, err
}

func (c *HTTPClient) GetItemMarkdown(ctx context.Context, id int64) (string, error) {
	return c.doText(ctx, http.MethodGet, fmt.Sprintf("/api/v1/items/%d/markdown", id))
}

func (c *HTTPClient) FetchItemFullText(ctx context.Context, id int64) (ItemDetail, error) {
	var out ItemDetail
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/items/%d/fulltext", id), nil, &out)
	return out, err
}

func (c *HTTPClient) PatchItemState(ctx context.Context, id int64, patch ItemStatePatch) (ItemSummary, error) {
	var out ItemSummary
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/items/%d/state", id), patch, &out)
	return out, err
}

func (c *HTTPClient) BatchItemState(ctx context.Context, ids []int64, patch ItemStatePatch) (BatchStateResponse, error) {
	payload := map[string]any{"ids": ids}
	if patch.Read != nil {
		payload["read"] = *patch.Read
	}
	if patch.Starred != nil {
		payload["starred"] = *patch.Starred
	}
	if patch.Later != nil {
		payload["later"] = *patch.Later
	}
	if patch.Hidden != nil {
		payload["hidden"] = *patch.Hidden
	}
	var out BatchStateResponse
	err := c.doJSON(ctx, http.MethodPatch, "/items/state", payload, &out)
	return out, err
}

func (c *HTTPClient) MarkAllRead(ctx context.Context, target MarkAllReadTarget) (BatchStateResponse, error) {
	var out BatchStateResponse
	err := c.doJSON(ctx, http.MethodPost, "/items/mark-all-read", target, &out)
	return out, err
}

func (c *HTTPClient) SetItemEmailImages(ctx context.Context, id int64, allowed bool) error {
	return c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/items/%d/email-images", id), map[string]bool{"allowed": allowed}, nil)
}

func (c *HTTPClient) CreateItemNote(ctx context.Context, id int64, input ItemNoteInput) (ItemNote, error) {
	var out ItemNote
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/items/%d/notes", id), input, &out)
	return out, err
}

func (c *HTTPClient) DeleteItemNote(ctx context.Context, id int64, noteID int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/items/%d/notes/%d", id, noteID), nil, nil)
}

func (c *HTTPClient) SavePodcastProgress(ctx context.Context, id int64, posSec, durSec float64) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/items/%d/podcast-progress", id), map[string]float64{
		"position_seconds": posSec,
		"duration_seconds": durSec,
	}, nil)
}

func (c *HTTPClient) streamSSE(ctx context.Context, path string, handleData func(raw []byte)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	if csrf := c.getCSRF(); csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := c.streamHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.parseError(resp, true)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4<<20)
	var frameLines []string
	flush := func() {
		if len(frameLines) == 0 {
			return
		}
		joined := strings.Join(frameLines, "\n")
		frameLines = frameLines[:0]
		if joined != "" {
			handleData([]byte(joined))
		}
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "data:") {
			frameLines = append(frameLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	flush()
	return scanner.Err()
}

func (c *HTTPClient) StreamSummary(ctx context.Context, itemID int64, onEvent func(SummaryStreamEvent)) error {
	return c.streamSSE(ctx, fmt.Sprintf("/items/%d/summary/stream", itemID), func(raw []byte) {
		var evt SummaryStreamEvent
		if json.Unmarshal(raw, &evt) == nil && onEvent != nil {
			onEvent(evt)
		}
	})
}

func (c *HTTPClient) StreamTranslation(ctx context.Context, itemID int64, force bool, onEvent func(TranslationStreamEvent)) error {
	suffix := ""
	if force {
		suffix = "?force=1"
	}
	return c.streamSSE(ctx, fmt.Sprintf("/items/%d/translation/stream%s", itemID, suffix), func(raw []byte) {
		var evt TranslationStreamEvent
		if json.Unmarshal(raw, &evt) == nil && onEvent != nil {
			onEvent(evt)
		}
	})
}

func (c *HTTPClient) GetSettings(ctx context.Context) (Settings, error) {
	var out Settings
	err := c.doJSON(ctx, http.MethodGet, "/settings", nil, &out)
	return out, err
}

func (c *HTTPClient) PatchSettings(ctx context.Context, patch map[string]any) (Settings, error) {
	var out Settings
	err := c.doJSON(ctx, http.MethodPatch, "/settings", patch, &out)
	return out, err
}

func (c *HTTPClient) TestAI(ctx context.Context) (AITestResponse, error) {
	var out AITestResponse
	err := c.doJSON(ctx, http.MethodPost, "/settings/ai/test", nil, &out)
	return out, err
}

func (c *HTTPClient) TestEmail(ctx context.Context, input EmailTestInput) (EmailTestResponse, error) {
	var out EmailTestResponse
	err := c.doJSON(ctx, http.MethodPost, "/settings/email/test", input, &out)
	return out, err
}

func (c *HTTPClient) RevealGlobalFeedToken(ctx context.Context) (string, error) {
	var res struct {
		Token string `json:"token"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/settings/feed-token/reveal", nil, &res)
	return res.Token, err
}

func (c *HTTPClient) ResetGlobalFeedToken(ctx context.Context) (string, error) {
	var res struct {
		TokenMasked string `json:"token_masked"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/settings/feed-token/reset", nil, &res)
	return res.TokenMasked, err
}

func (c *HTTPClient) BackupNow(ctx context.Context) (BackupSettings, error) {
	var out BackupSettings
	err := c.doJSON(ctx, http.MethodPost, "/backup", nil, &out)
	return out, err
}

func (c *HTTPClient) DownloadBackup(ctx context.Context) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/backup/download", nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.streamHTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", c.parseError(resp, true)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	if err != nil {
		return nil, "", err
	}
	filename := "rill-backup.db"
	if disp := resp.Header.Get("Content-Disposition"); disp != "" {
		if _, after, ok := strings.Cut(disp, "filename="); ok {
			trimmed := strings.Trim(strings.TrimSpace(after), `"`)
			if trimmed != "" {
				filename = trimmed
			}
		}
	}
	return data, filename, nil
}

func (c *HTTPClient) RestoreBackup(ctx context.Context, filename string, data []byte) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if strings.TrimSpace(filename) == "" {
		filename = "rill-backup.db"
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return err
	}
	if _, err := fw.Write(data); err != nil {
		return err
	}
	_ = mw.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/backup/restore", &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if csrf := c.getCSRF(); csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := c.streamHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.parseError(resp, true)
	}
	return nil
}

func (c *HTTPClient) ScanWeRead(ctx context.Context) (WechatQRCode, error) {
	var out WechatQRCode
	err := c.doJSON(ctx, http.MethodPost, "/wechat/weread/scan", nil, &out)
	return out, err
}

func (c *HTTPClient) WeReadScanStatus(ctx context.Context) (WeReadScanStatus, error) {
	var out WeReadScanStatus
	err := c.doJSON(ctx, http.MethodGet, "/wechat/weread/scan/status", nil, &out)
	return out, err
}

func (c *HTTPClient) WechatResolveArticle(ctx context.Context, rawURL string) (WechatAccount, error) {
	var res struct {
		Account WechatAccount `json:"account"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/wechat/resolve", map[string]string{"url": rawURL}, &res)
	return res.Account, err
}

func (c *HTTPClient) CreateWechatSource(ctx context.Context, account, name, avatar string, folderID *int64, opts ...CreateWechatOptions) (Source, error) {
	body := map[string]any{
		"account":   account,
		"name":      name,
		"avatar":    avatar,
		"folder_id": folderID,
	}
	if len(opts) > 0 {
		option := opts[0]
		if option.RefreshSeconds > 0 {
			body["refresh_seconds"] = option.RefreshSeconds
		}
		if option.RetentionDays > 0 {
			body["retention_days"] = option.RetentionDays
		}
		if option.RetentionMaxItems > 0 {
			body["retention_max_items"] = option.RetentionMaxItems
		}
	}
	var out Source
	err := c.doJSON(ctx, http.MethodPost, "/wechat/sources", body, &out)
	return out, err
}

func (c *HTTPClient) GetChannels(ctx context.Context) ([]PushChannel, error) {
	var out []PushChannel
	err := c.doJSON(ctx, http.MethodGet, "/channels", nil, &out)
	return out, err
}

func (c *HTTPClient) CreateChannel(ctx context.Context, input PushChannelInput) (int64, error) {
	var res struct {
		ID int64 `json:"id"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/channels", input, &res)
	return res.ID, err
}

func (c *HTTPClient) UpdateChannel(ctx context.Context, id int64, input PushChannelInput) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/channels/%d", id), input, nil)
}

func (c *HTTPClient) DeleteChannel(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/channels/%d", id), nil, nil)
}

func (c *HTTPClient) TestChannel(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/channels/%d/test", id), nil, nil)
}

func (c *HTTPClient) GetDigestRules(ctx context.Context) ([]DigestRule, error) {
	var out []DigestRule
	err := c.doJSON(ctx, http.MethodGet, "/digest/rules", nil, &out)
	return out, err
}

func (c *HTTPClient) CreateDigestRule(ctx context.Context, input DigestRuleInput) (int64, error) {
	var res struct {
		ID int64 `json:"id"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/digest/rules", input, &res)
	return res.ID, err
}

func (c *HTTPClient) UpdateDigestRule(ctx context.Context, id int64, input DigestRuleInput) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/digest/rules/%d", id), input, nil)
}

func (c *HTTPClient) DeleteDigestRule(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/digest/rules/%d", id), nil, nil)
}

func (c *HTTPClient) GetDigestReports(ctx context.Context, limit int) ([]DigestReport, error) {
	var out []DigestReport
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/digest/reports?limit=%d", limit), nil, &out)
	return out, err
}

func (c *HTTPClient) RunDigestRule(ctx context.Context, id int64) (DigestReport, error) {
	var out DigestReport
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/digest/rules/%d/run", id), nil, &out)
	return out, err
}

func (c *HTTPClient) PushDigestReport(ctx context.Context, id int64) (string, error) {
	var res struct {
		PushStatus string `json:"push_status"`
	}
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/digest/reports/%d/push", id), nil, &res)
	return res.PushStatus, err
}

func (c *HTTPClient) GetFilterRules(ctx context.Context) ([]FilterRule, error) {
	var out []FilterRule
	err := c.doJSON(ctx, http.MethodGet, "/filters/rules", nil, &out)
	return out, err
}

func (c *HTTPClient) CreateFilterRule(ctx context.Context, input FilterRuleInput) (int64, error) {
	var res struct {
		ID int64 `json:"id"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/filters/rules", input, &res)
	return res.ID, err
}

func (c *HTTPClient) UpdateFilterRule(ctx context.Context, id int64, input FilterRuleInput) error {
	return c.doJSON(ctx, http.MethodPut, fmt.Sprintf("/filters/rules/%d", id), input, nil)
}

func (c *HTTPClient) DeleteFilterRule(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/filters/rules/%d", id), nil, nil)
}

func (c *HTTPClient) ApplyFilterRule(ctx context.Context, id int64) (int, error) {
	var res struct {
		Affected int `json:"affected"`
	}
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/filters/rules/%d/apply", id), nil, &res)
	return res.Affected, err
}

func (c *HTTPClient) GetMCPTokens(ctx context.Context) ([]MCPToken, error) {
	var out []MCPToken
	err := c.doJSON(ctx, http.MethodGet, "/mcp/tokens", nil, &out)
	return out, err
}

func (c *HTTPClient) CreateMCPToken(ctx context.Context, name string) (MCPTokenCreated, error) {
	var out MCPTokenCreated
	err := c.doJSON(ctx, http.MethodPost, "/mcp/tokens", map[string]string{"name": name}, &out)
	return out, err
}

func (c *HTTPClient) UpdateMCPToken(ctx context.Context, id int64, patch map[string]any) error {
	return c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/mcp/tokens/%d", id), patch, nil)
}

func (c *HTTPClient) DeleteMCPToken(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/mcp/tokens/%d", id), nil, nil)
}
