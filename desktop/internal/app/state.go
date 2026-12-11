package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rill-desktop/internal/api"
	"rill-desktop/internal/config"
	"rill-desktop/internal/reader"
	"rill-desktop/internal/shell"
	"rill-desktop/internal/theme"
	"rill/embedded"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/components/command"
)

// FilterType selects the active article scope in the sidebar.
type FilterType string

const (
	FilterInbox   FilterType = "inbox"
	FilterUnread  FilterType = "unread"
	FilterStarred FilterType = "starred"
	FilterLater   FilterType = "later"
	FilterNotes   FilterType = "notes"
	FilterRead    FilterType = "read"
	FilterSource  FilterType = "source"
	FilterFolder  FilterType = "folder"
)

// ReaderFilter identifies the current sidebar filter target.
type ReaderFilter struct {
	Type FilterType
	ID   int64
}

// ArticleEntry represents a visible item in the middle list (optionally carrying
// duplicate items merged under the same normalized title).
type ArticleEntry struct {
	Item       api.ItemSummary
	Duplicates []api.ItemSummary
}

// ReaderWebView abstracts mygo.WebView so headless ui.NewTester tests can run
// without native WKWebView while real desktop builds embed WKWebView.
type ReaderWebView interface {
	LoadHTML(html, baseURL string) error
	SetBackgroundColor(hex string) error
	Focus()
}

// MyGoReaderWebView adapts *mygo.WebView to ReaderWebView.
type MyGoReaderWebView struct {
	View *mygo.WebView
}

func (m MyGoReaderWebView) LoadHTML(html, baseURL string) error {
	if m.View == nil {
		return nil
	}
	m.View.Page().LoadHTML(html, baseURL)
	return nil
}

func (m MyGoReaderWebView) SetBackgroundColor(hex string) error {
	if m.View == nil {
		return nil
	}
	return m.View.SetBackgroundColor(hex)
}

func (m MyGoReaderWebView) Focus() {
	if m.View != nil {
		m.View.Focus()
	}
}

// App owns the entire desktop state machine, API interactions, and UI bindings.
type App struct {
	cfg     config.Config
	cfgPath string
	client  api.Client

	shell        *shell.Shell
	win          *mygo.Window
	readerWV     ReaderWebView
	readerWVNode ui.NativeWebView
	services     ui.Services

	// invokeUI schedules a state mutation + redraw on the UI thread.
	invokeUI func(fn func())

	images *ImageStore

	// Standalone local backend & recovery state
	localServer      *embedded.Server
	StartLocalServer func() (*embedded.Server, error)
	DataDir          string
	CacheDir         string
	LocalBootErr     string
	ShowConnect      bool
	ConnectBusy      bool
	ConnectError     string

	// Navigation & list filters
	Filter          ReaderFilter
	ReadFilterIndex int // 0=全部, 1=未读, 2=已读
	SourceQuery     string
	ArticleQuery    string
	LastSearchSent  string
	MergeDuplicates bool

	// Collapsed folders map
	CollapsedFolders map[int64]bool

	// Loaded data
	Folders    []api.Folder
	Sources    []api.Source
	Items      []api.ItemSummary
	Entries    []ArticleEntry
	Stats      api.ReaderStats
	NextCursor string

	LoadingInit   bool
	LoadingItems  bool
	LoadingMore   bool
	LoadingDetail bool
	Refreshing    bool

	// Article selection & multi-select
	ListState       components.ListState
	SelectedIdx     int
	SelectedItemID  int64
	ActiveDetail    *api.ItemDetail
	BatchMode       bool
	MultiSelection  ui.Selection[int64]
	ShowBatchNotice string

	// Reader state
	RenderedDoc          reader.RenderedDoc
	LastRenderedSignature string
	FocusMode            bool
	ShowNotes            bool
	ShowSummary           bool
	TranslationModeIdx   int // 0=译文, 1=原文, 2=双语
	ShowTranslation      bool
	SummaryStreaming     bool
	SummaryStreamText    string
	TranslationStreaming bool
	TranslationStreamBuf string
	EmailAllowedItems    map[int64]bool
	NoteQuoteInput       string
	NoteBodyInput        string
	PodcastPlaying       bool
	PodcastPosSec        float64
	PodcastDurSec        float64

	// Image lightbox preview
	ImagePreviewOpen bool
	PreviewImages    []string
	PreviewIndex     int
	PreviewZoom      float32

	// Command palette & dialogs
	CmdOpen  bool
	CmdState command.State

	SettingsOpen  bool
	SettingsState components.SettingsState
	SettingsData  api.Settings
	SettingsLoaded bool

	// Automation / MCP / Source settings data
	Channels      []api.PushChannel
	DigestRules   []api.DigestRule
	DigestReports []api.DigestReport
	FilterRules   []api.FilterRule
	MCPTokens     []api.MCPToken
	NewMCPToken   string
	NewMCPName    string
	RevealedFeed  string

	// Source modals
	AddSourceOpen       bool
	AddSourceTab        int // 0=链接/发现, 1=搜索创作者
	AddSourceURL        string
	AddSourceCandidates []api.ResolveCandidate
	AddSourceCreatorQ   string
	AddSourceCreators   []api.CreatorSearchCandidate
	AddSourcePicked     map[string]bool
	AddSourceFolderIdx  int
	AddSourceRefresh    string // 新订阅源的刷新间隔（秒），默认 "1800"
	AddSourceBusy       bool
	AddSourceError      string

	EditSourceOpen    bool
	EditSourceID      int64
	EditSourceName    string
	EditSourceFeedURL string
	EditSourceFallURL string
	EditSourceEnabled bool
	EditSourceFullTxt bool
	EditSourceRefresh string
	EditSourceHealth  *api.SourceHealth
	EditSourceConfirm bool

	WatchSourceOpen     bool
	WatchSourceID       int64
	WatchEnabled        bool
	WatchModeIdx        int // 0=batch, 1=each
	WatchAI             bool
	WatchChannelChecked map[int64]bool

	// Settings editable drafts
	SettingsDraftDirty     bool
	ReadingFontIdx         int // 0=sans, 1=serif
	ReadingSizeIdx         int // maps to 15..22
	ReadingWidthIdx        int // maps to 600..820
	ReadingLineHeightIdx   int // maps to 1.60, 1.75, 1.85, 2.00
	ReadingHideRead        bool
	ReadingAutoRead        bool
	ReadingRememberPos     bool
	ReaderFontFamily       string
	AIEnabled              bool
	AIProvider             string
	AIModel                string
	AIBaseURL              string
	AIKeyInput             string
	AIAutoSummary          bool
	AIAutoTranslate        bool
	AISummaryStyleIdx      int // 0=bullets, 1=one
	AITargetLang           string
	AITargetLangIdx        int // 0=zh-CN, 1=en, 2=ja, 3=ko
	AICustomPrompt         string
	AIPromptSummaryBullets string
	AIPromptSummaryOne     string
	AIPromptDigestBatch    string
	AIPromptDigestMerge    string
	EmailEnabled           bool
	EmailBlockRemoteImages bool
	EmailSelectedIdx       int
	EmailAccountID         string
	EmailHost              string
	EmailPort              string
	EmailUser              string
	EmailPass              string
	EmailFolder            string
	EmailInterval          string
	EmailPollIdx           int // 0=5, 1=15, 2=30, 3=60
	EmailSyncLimitIdx      int // 0=20, 1=60, 2=100, 3=200
	MCPEnabled             bool
	AITestStatus           string
	EmailTestStatus        string
	BackupStatus           string
	BackupDaily            bool
	BackupKeepIdx          int // 0=3, 1=7, 2=14, 3=30
	BackupBusy             bool
	WechatEnabled          bool
	WechatScanning         bool
	WechatQRError          string
	wechatScanGen          int64
	WechatURLInput         string
	WechatResolved         *api.WechatAccount
	WechatQR               *api.WechatQRCode
	WechatScanText         string
	NewChannelName         string
	NewChannelKindIdx      int // 0=feishu, 1=generic_webhook
	NewChannelURL          string
	NewChannelSecret       string
	NewDigestName          string
	NewDigestPeriodIdx     int // 0=daily, 1=weekly
	NewDigestTime          string
	NewDigestOnlyUnread    bool
	NewDigestPushEmpty     bool
	NewDigestChannelChecked map[int64]bool
	NewFilterName          string
	NewFilterPattern       string
	NewFilterRegex         bool
	NewFilterMatchIdx      int // 0=title, 1=content, 2=any
	NewFilterActionIdx     int // 0=hide, 1=mark_read
	SplitListWidth         float32

	// Cancellation & toast queue
	mu            sync.Mutex
	pendingToasts []ui.Toast
	itemsCancel   context.CancelFunc
	detailCancel  context.CancelFunc
	aiCancel      context.CancelFunc
}

// NewApp constructs the Rill desktop application state from persisted config.
func NewApp(cfg config.Config, cfgPath string, client api.Client) *App {
	if cfg.SidebarWidth <= 0 {
		cfg.SidebarWidth = 240
	}
	if cfg.ListWidth <= 0 {
		cfg.ListWidth = 380
	}
	a := &App{
		cfg:                 cfg,
		cfgPath:             cfgPath,
		client:              client,
		DataDir:             cfg.EffectiveDataDir(),
		CacheDir:            cfg.EffectiveCacheDir(),
		Filter:              parseSavedFilter(cfg),
		ReadFilterIndex:     parseReadFilterIndex(cfg.LastReadFilter),
		MergeDuplicates:     cfg.MergeDuplicatesEnabled(),
		CollapsedFolders:        map[int64]bool{},
		EmailAllowedItems:       map[int64]bool{},
		AddSourcePicked:         map[string]bool{},
		AddSourceRefresh:        strconv.Itoa(defaultRefreshSeconds),
		WatchChannelChecked:     map[int64]bool{},
		NewDigestChannelChecked: map[int64]bool{},
		NewDigestTime:           "08:30",
		NewDigestOnlyUnread:     true,
		SelectedIdx:             -1,
		PreviewZoom:         1.0,
		SplitListWidth:      cfg.ListWidth,
		ShowConnect:         !cfg.DemoMode && client == nil,
	}
	for _, id := range cfg.CollapsedFolders {
		a.CollapsedFolders[id] = true
	}
	a.ListState = components.ListState{
		Selected:   &a.SelectedIdx,
		Key:        func(i int) any { return a.entryKey(i) },
		Label:      func(i int) string { return a.entryLabel(i) },
		KeepOffset: true,
		OnChange: func() {
			if a.SelectedIdx >= 0 && a.SelectedIdx < len(a.Entries) {
				a.SelectItem(a.Entries[a.SelectedIdx].Item.ID)
			}
		},
		OnSubmit: func(i int) {
			if i >= 0 && i < len(a.Entries) {
				a.SelectItem(a.Entries[i].Item.ID)
			}
		},
	}

	var httpC *http.Client
	imgBaseURL := cfg.ServerURL
	if hc, ok := client.(*api.HTTPClient); ok && hc != nil {
		httpC = hc.HTTP()
		if hc.BaseURL() != "" {
			imgBaseURL = hc.BaseURL()
		}
	}
	a.images = NewImageStore(imgBaseURL, httpC, func() {
		a.runOnUI(func() {})
	})
	return a
}

func parseSavedFilter(cfg config.Config) ReaderFilter {
	switch FilterType(cfg.LastFilterType) {
	case FilterUnread:
		return ReaderFilter{Type: FilterUnread}
	case FilterStarred:
		return ReaderFilter{Type: FilterStarred}
	case FilterLater:
		return ReaderFilter{Type: FilterLater}
	case FilterNotes:
		return ReaderFilter{Type: FilterNotes}
	case FilterRead:
		return ReaderFilter{Type: FilterRead}
	case FilterSource:
		if cfg.LastFilterID > 0 {
			return ReaderFilter{Type: FilterSource, ID: cfg.LastFilterID}
		}
	case FilterFolder:
		if cfg.LastFilterID > 0 {
			return ReaderFilter{Type: FilterFolder, ID: cfg.LastFilterID}
		}
	}
	return ReaderFilter{Type: FilterInbox}
}

func parseReadFilterIndex(raw string) int {
	switch raw {
	case "unread":
		return 1
	case "read":
		return 2
	default:
		return 0
	}
}

func (a *App) readFilterString() string {
	switch a.ReadFilterIndex {
	case 1:
		return "unread"
	case 2:
		return "read"
	default:
		return "all"
	}
}

// SetUIInvoker sets the thread-safe UI dispatch function (defaults to win.Update).
func (a *App) SetUIInvoker(fn func(func())) {
	a.invokeUI = fn
}

func (a *App) runOnUI(fn func()) {
	if a.invokeUI != nil {
		a.invokeUI(fn)
		return
	}
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// Toast pushes a non-blocking toast to display on the next UI frame.
func (a *App) Toast(kind, msg string) {
	if strings.TrimSpace(msg) == "" {
		return
	}
	a.mu.Lock()
	a.pendingToasts = append(a.pendingToasts, ui.Toast{
		Title: msg,
		Type:  kind,
	})
	a.mu.Unlock()
	if a.services != (ui.Services{}) {
		a.services.Invalidate()
	}
}

func (a *App) flushToasts(c *ui.Context) {
	a.mu.Lock()
	list := a.pendingToasts
	a.pendingToasts = nil
	a.mu.Unlock()
	for _, t := range list {
		c.AddToast(t)
	}
}

// SaveConfig persists current UI layout and connection state to disk.
func (a *App) SaveConfig() {
	if a.cfgPath == "" {
		return
	}
	a.cfg.LastFilterType = string(a.Filter.Type)
	a.cfg.LastFilterID = a.Filter.ID
	a.cfg.LastReadFilter = a.readFilterString()
	a.cfg.LastItemID = a.SelectedItemID
	a.cfg.SetMergeDuplicates(a.MergeDuplicates)
	a.cfg.ListWidth = a.SplitListWidth
	if a.shell != nil {
		a.cfg.SidebarWidth = a.shell.LeftWidth()
		a.cfg.SidebarCollapsed = !a.shell.LeftExpanded()
	}
	var collapsed []int64
	for id, ok := range a.CollapsedFolders {
		if ok {
			collapsed = append(collapsed, id)
		}
	}
	a.cfg.CollapsedFolders = collapsed
	_ = config.Save(a.cfgPath, a.cfg)
}

// CurrentTheme resolves the active *ui.Theme and Rill Tokens from system appearance + overrides.
func (a *App) CurrentTheme(c *ui.Context) (*ui.Theme, theme.Tokens) {
	dark := c.Theme().Dark
	switch a.cfg.ThemeOverride {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	return theme.Build(dark, a.cfg.AccentOverride, c.Preferences())
}

// SetLocalPaths records the resolved local database and media cache directories.
func (a *App) SetLocalPaths(dataDir, cacheDir string) {
	if strings.TrimSpace(dataDir) != "" {
		a.DataDir = dataDir
	}
	if strings.TrimSpace(cacheDir) != "" {
		a.CacheDir = cacheDir
	}
}

// AttachLocalServer binds the running embedded local backend instance for lifecycle cleanup.
func (a *App) AttachLocalServer(srv *embedded.Server) {
	a.localServer = srv
	if srv != nil {
		if srv.DataDir() != "" {
			a.DataDir = srv.DataDir()
		}
		if srv.CacheDir() != "" {
			a.CacheDir = srv.CacheDir()
		}
	}
}

// SetLocalBootError stores an embedded backend startup error to present in recovery view.
func (a *App) SetLocalBootError(errMsg string) {
	a.LocalBootErr = strings.TrimSpace(errMsg)
	if a.LocalBootErr != "" {
		a.ConnectError = a.LocalBootErr
		a.ShowConnect = true
	}
}

// CloseLocalServer gracefully shuts down the embedded backend if running.
func (a *App) CloseLocalServer() {
	if a.localServer != nil {
		_ = a.localServer.Close()
		a.localServer = nil
	}
}

// Bootstrap initializes the standalone local backend or demo data on startup.
func (a *App) Bootstrap() {
	if a.LocalBootErr != "" {
		a.ShowConnect = true
		return
	}
	if a.cfg.DemoMode || (a.client != nil && a.client.IsDemo()) {
		a.ShowConnect = false
		a.ReloadAll()
		return
	}
	a.CheckSessionAndLoad()
}

// CheckSessionAndLoad probes /api/v1/auth/csrf on the active backend and loads data.
func (a *App) CheckSessionAndLoad() {
	if a.client == nil {
		a.ShowConnect = true
		return
	}
	a.ConnectBusy = true
	a.ConnectError = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		sess, err := a.client.GetSession(ctx)
		a.runOnUI(func() {
			a.ConnectBusy = false
			if err != nil {
				a.ShowConnect = true
				a.ConnectError = fmt.Sprintf("无法连接本地引擎：%v", err)
				return
			}
			if !sess.Authenticated {
				a.ShowConnect = true
				a.ConnectError = "本地会话未就绪"
				return
			}
			a.ShowConnect = false
			a.LocalBootErr = ""
			a.ReloadAll()
		})
	}()
}

// EnterDemoMode switches the app into offline demo preview mode.
func (a *App) EnterDemoMode() {
	a.cfg.DemoMode = true
	a.client = api.NewMockClient()
	a.ShowConnect = false
	a.ConnectError = ""
	a.LocalBootErr = ""
	a.ActiveDetail = nil
	a.SelectedIdx = -1
	a.SelectedItemID = 0
	a.LastRenderedSignature = ""
	a.images.SetServerURL("", nil)
	a.SaveConfig()
	a.Toast(components.ToastInfo, "已进入离线演示模式")
	a.ReloadAll()
}

// EnterLocalMode switches from demo/recovery back to the local embedded SQLite backend.
func (a *App) EnterLocalMode() {
	if a.ConnectBusy {
		return
	}
	a.ConnectBusy = true
	a.ConnectError = ""
	a.LocalBootErr = ""
	go func() {
		srv := a.localServer
		if srv == nil && a.StartLocalServer != nil {
			started, err := a.StartLocalServer()
			if err != nil {
				a.runOnUI(func() {
					a.ConnectBusy = false
					a.LocalBootErr = err.Error()
					a.ConnectError = err.Error()
					a.ShowConnect = true
					a.Toast(components.ToastError, "启动本地引擎失败："+err.Error())
				})
				return
			}
			srv = started
		}
		if srv == nil {
			a.runOnUI(func() {
				a.ConnectBusy = false
				a.LocalBootErr = "本地后端实例不可用"
				a.ConnectError = a.LocalBootErr
				a.ShowConnect = true
			})
			return
		}
		cli, err := api.NewHTTPClient(srv.BaseURL(), nil)
		if err != nil {
			a.runOnUI(func() {
				a.ConnectBusy = false
				a.LocalBootErr = err.Error()
				a.ConnectError = err.Error()
				a.ShowConnect = true
			})
			return
		}
		a.runOnUI(func() {
			a.AttachLocalServer(srv)
			a.cfg.DemoMode = false
			a.client = cli
			a.ShowConnect = false
			a.ConnectBusy = false
			a.LocalBootErr = ""
			a.ConnectError = ""
			a.ActiveDetail = nil
			a.SelectedIdx = -1
			a.SelectedItemID = 0
			a.LastRenderedSignature = ""
			a.images.SetServerURL(srv.BaseURL(), cli.HTTP())
			a.SaveConfig()
			a.Toast(components.ToastSuccess, "已切换至本地单机数据库")
			a.CheckSessionAndLoad()
		})
	}()
}

// ReloadAll fetches folders, sources, stats, settings, and the active item page.
func (a *App) ReloadAll() {
	if a.client == nil {
		return
	}
	a.LoadingInit = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		folders, fErr := a.client.GetFolders(ctx)
		sources, sErr := a.client.GetSources(ctx)
		stats, stErr := a.client.GetReaderStats(ctx)
		settings, setErr := a.client.GetSettings(ctx)
		a.runOnUI(func() {
			a.LoadingInit = false
			if fErr == nil {
				a.Folders = folders
			}
			if sErr == nil {
				a.Sources = sources
			}
			if stErr == nil {
				a.Stats = stats
			}
			if setErr == nil {
				a.SettingsData = settings
				a.SettingsLoaded = true
				a.syncReadingDraftFromSettings()
			}
			a.LoadItems(true)
		})
	}()
}

// LoadItems fetches the current filtered article list (resetting offset when reset=true).
func (a *App) LoadItems(reset bool) {
	if a.client == nil {
		return
	}
	if a.itemsCancel != nil {
		a.itemsCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.itemsCancel = cancel

	if reset {
		a.NextCursor = ""
		a.LoadingItems = true
	} else {
		if a.NextCursor == "" {
			return
		}
		a.LoadingMore = true
	}

	q := a.buildItemQuery(a.NextCursor)
	go func() {
		defer cancel()
		page, err := a.client.GetItems(ctx, q)
		if ctx.Err() != nil {
			return
		}
		a.runOnUI(func() {
			a.LoadingItems = false
			a.LoadingMore = false
			if err != nil {
				a.Toast(components.ToastError, "加载文章失败："+err.Error())
				return
			}
			if reset {
				a.Items = page.Items
			} else {
				a.Items = append(a.Items, page.Items...)
			}
			if page.NextCursor != nil {
				a.NextCursor = *page.NextCursor
			} else {
				a.NextCursor = ""
			}
			a.rebuildEntries()

			// Auto-select first item or keep active selection if still visible.
			if len(a.Entries) > 0 {
				idx := a.findEntryIndexByItemID(a.SelectedItemID)
				if idx < 0 {
					idx = 0
				}
				a.SelectedIdx = idx
				a.SelectItem(a.Entries[idx].Item.ID)
			} else {
				a.SelectedIdx = -1
				a.SelectedItemID = 0
				a.ActiveDetail = nil
			}
		})
	}()
}

func (a *App) buildItemQuery(cursor string) api.ItemQuery {
	q := api.ItemQuery{
		Q:      strings.TrimSpace(a.ArticleQuery),
		Limit:  50,
		Cursor: cursor,
	}
	switch a.Filter.Type {
	case FilterUnread:
		q.Unread = true
	case FilterStarred:
		q.Starred = true
	case FilterLater:
		q.Later = true
	case FilterNotes:
		q.Notes = true
	case FilterRead:
		q.Read = true
	case FilterSource:
		q.SourceID = a.Filter.ID
	case FilterFolder:
		q.FolderID = a.Filter.ID
	}
	switch a.ReadFilterIndex {
	case 1:
		q.Unread = true
		q.Read = false
	case 2:
		q.Read = true
		q.Unread = false
	}
	return q
}

func (a *App) rebuildEntries() {
	if !a.MergeDuplicates {
		out := make([]ArticleEntry, len(a.Items))
		for i, it := range a.Items {
			out[i] = ArticleEntry{Item: it}
		}
		a.Entries = out
		return
	}
	seen := make(map[string]int, len(a.Items))
	var out []ArticleEntry
	for _, it := range a.Items {
		norm := normalizeTitleKey(it.Title)
		if idx, ok := seen[norm]; ok && norm != "" {
			out[idx].Duplicates = append(out[idx].Duplicates, it)
			continue
		}
		if norm != "" {
			seen[norm] = len(out)
		}
		out = append(out, ArticleEntry{Item: it})
	}
	a.Entries = out
}

func normalizeTitleKey(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	return strings.Join(strings.Fields(s), " ")
}

func (a *App) entryKey(i int) any {
	if i >= 0 && i < len(a.Entries) {
		return a.Entries[i].Item.ID
	}
	return i
}

func (a *App) entryLabel(i int) string {
	if i >= 0 && i < len(a.Entries) {
		return a.Entries[i].Item.Title
	}
	return ""
}

func (a *App) findEntryIndexByItemID(id int64) int {
	if id == 0 {
		return -1
	}
	for i, e := range a.Entries {
		if e.Item.ID == id {
			return i
		}
	}
	return -1
}

// SelectItem loads full article detail and updates reader rendering & WebView.
func (a *App) SelectItem(id int64) {
	if id == 0 || a.client == nil {
		return
	}
	if a.detailCancel != nil {
		a.detailCancel()
	}
	a.SelectedItemID = id
	if idx := a.findEntryIndexByItemID(id); idx >= 0 {
		a.SelectedIdx = idx
	}
	a.LoadingDetail = true
	a.SummaryStreaming = false
	a.SummaryStreamText = ""
	a.TranslationStreaming = false
	a.TranslationStreamBuf = ""
	a.LastRenderedSignature = ""

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.detailCancel = cancel
	go func() {
		defer cancel()
		detail, err := a.client.GetItem(ctx, id)
		if ctx.Err() != nil {
			return
		}
		a.runOnUI(func() {
			a.LoadingDetail = false
			if err != nil {
				a.Toast(components.ToastError, "读取正文失败："+err.Error())
				return
			}
			a.ActiveDetail = &detail
			a.PodcastPosSec = detail.PodcastPositionSeconds
			a.PodcastDurSec = detail.PodcastDurationSeconds
			// Respect auto-mark-read when opening an unread item.
			if detail.ReadAt == nil && a.SettingsData.Reader.AutoRead {
				a.ToggleItemRead(detail.ID, true)
			}
		})
	}()
}

// ToggleItemRead marks an item read or unread and refreshes counts.
func (a *App) ToggleItemRead(id int64, read bool) {
	if a.client == nil || id == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		updated, err := a.client.PatchItemState(ctx, id, api.ItemStatePatch{Read: &read})
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "更新已读状态失败："+err.Error()) })
			return
		}
		stats, _ := a.client.GetReaderStats(ctx)
		sources, _ := a.client.GetSources(ctx)
		a.runOnUI(func() {
			a.applyUpdatedItem(updated)
			a.Stats = stats
			if len(sources) > 0 {
				a.Sources = sources
			}
		})
	}()
}

// ToggleItemStarred toggles starred status on an item.
func (a *App) ToggleItemStarred(id int64, starred bool) {
	if a.client == nil || id == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		updated, err := a.client.PatchItemState(ctx, id, api.ItemStatePatch{Starred: &starred})
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "收藏操作失败："+err.Error()) })
			return
		}
		stats, _ := a.client.GetReaderStats(ctx)
		a.runOnUI(func() {
			a.applyUpdatedItem(updated)
			a.Stats = stats
		})
	}()
}

// ToggleItemLater toggles read-later status on an item.
func (a *App) ToggleItemLater(id int64, later bool) {
	if a.client == nil || id == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		updated, err := a.client.PatchItemState(ctx, id, api.ItemStatePatch{Later: &later})
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "稍后读操作失败："+err.Error()) })
			return
		}
		stats, _ := a.client.GetReaderStats(ctx)
		a.runOnUI(func() {
			a.applyUpdatedItem(updated)
			a.Stats = stats
		})
	}()
}

func (a *App) applyUpdatedItem(updated api.ItemSummary) {
	for i := range a.Items {
		if a.Items[i].ID == updated.ID {
			a.Items[i] = updated
			break
		}
	}
	if a.ActiveDetail != nil && a.ActiveDetail.ID == updated.ID {
		a.ActiveDetail.ItemSummary = updated
	}
	a.rebuildEntries()
}

// MarkAllRead marks all items in the current filter (or specified source/folder) as read.
func (a *App) MarkAllRead() {
	if a.client == nil {
		return
	}
	target := api.MarkAllReadTarget{}
	switch a.Filter.Type {
	case FilterSource:
		target.SourceID = a.Filter.ID
	case FilterFolder:
		target.FolderID = a.Filter.ID
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := a.client.MarkAllRead(ctx, target)
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "全部已读失败："+err.Error()) })
			return
		}
		a.runOnUI(func() {
			a.Toast(components.ToastSuccess, fmt.Sprintf("已标记 %d 篇文章为已读", res.Updated))
			a.ReloadAll()
		})
	}()
}

// BatchUpdateSelected applies a state patch to all multi-selected items.
func (a *App) BatchUpdateSelected(patch api.ItemStatePatch) {
	if a.client == nil {
		return
	}
	var ids []int64
	for id := range a.MultiSelection.All() {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := a.client.BatchItemState(ctx, ids, patch)
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "批量操作失败："+err.Error()) })
			return
		}
		a.runOnUI(func() {
			a.MultiSelection.Clear()
			a.BatchMode = false
			a.Toast(components.ToastSuccess, fmt.Sprintf("已更新 %d 篇文章", res.Updated))
			a.ReloadAll()
		})
	}()
}

// RefreshAll triggers refresh on enabled sources and reloads list.
func (a *App) RefreshAll() {
	if a.client == nil || a.Refreshing {
		return
	}
	a.Refreshing = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if a.Filter.Type == FilterSource && a.Filter.ID > 0 {
			_, _ = a.client.RefreshSource(ctx, a.Filter.ID)
		} else {
			for _, src := range a.Sources {
				if src.Enabled {
					_, _ = a.client.RefreshSource(ctx, src.ID)
				}
			}
		}
		a.runOnUI(func() {
			a.Refreshing = false
			a.Toast(components.ToastSuccess, "订阅源已刷新")
			a.ReloadAll()
		})
	}()
}

// StartSummary streams an AI summary for the currently active item.
func (a *App) StartSummary() {
	if a.client == nil || a.ActiveDetail == nil {
		return
	}
	if a.aiCancel != nil {
		a.aiCancel()
	}
	itemID := a.ActiveDetail.ID
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	a.aiCancel = cancel
	a.SummaryStreaming = true
	a.SummaryStreamText = ""
	a.ShowSummary = true
	a.ShowNotes = false

	go func() {
		defer cancel()
		err := a.client.StreamSummary(ctx, itemID, func(ev api.SummaryStreamEvent) {
			if ctx.Err() != nil {
				return
			}
			a.runOnUI(func() {
				if a.ActiveDetail == nil || a.ActiveDetail.ID != itemID {
					return
				}
				switch ev.Type {
				case "delta":
					a.SummaryStreamText += ev.Text
				case "done":
					a.SummaryStreaming = false
					if ev.Summary != nil {
						a.ActiveDetail.Summary = ev.Summary
					}
				case "error":
					a.SummaryStreaming = false
					a.Toast(components.ToastError, "AI 摘要失败："+ev.Message)
				}
			})
		})
		a.runOnUI(func() {
			a.SummaryStreaming = false
			if err != nil && ctx.Err() == nil {
				a.Toast(components.ToastError, "AI 摘要失败："+err.Error())
			}
		})
	}()
}

// StartTranslation streams an AI translation for the currently active item.
func (a *App) StartTranslation(force bool) {
	if a.client == nil || a.ActiveDetail == nil {
		return
	}
	if a.aiCancel != nil {
		a.aiCancel()
	}
	itemID := a.ActiveDetail.ID
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	a.aiCancel = cancel
	a.ShowTranslation = true
	a.TranslationStreaming = true
	a.TranslationStreamBuf = ""

	go func() {
		defer cancel()
		err := a.client.StreamTranslation(ctx, itemID, force, func(ev api.TranslationStreamEvent) {
			if ctx.Err() != nil {
				return
			}
			a.runOnUI(func() {
				if a.ActiveDetail == nil || a.ActiveDetail.ID != itemID {
					return
				}
				switch ev.Type {
				case "delta":
					a.TranslationStreamBuf += ev.Text
				case "done":
					a.TranslationStreaming = false
					if ev.Translation != nil {
						a.ActiveDetail.Translation = ev.Translation
						a.LastRenderedSignature = ""
					}
				case "error":
					a.TranslationStreaming = false
					a.Toast(components.ToastError, "AI 翻译失败："+ev.Message)
				}
			})
		})
		a.runOnUI(func() {
			a.TranslationStreaming = false
			if err != nil && ctx.Err() == nil {
				a.Toast(components.ToastError, "AI 翻译失败："+err.Error())
			}
		})
	}()
}

// AddNote appends a reading note to the active item.
func (a *App) AddNote() {
	if a.client == nil || a.ActiveDetail == nil {
		return
	}
	body := strings.TrimSpace(a.NoteBodyInput)
	quote := strings.TrimSpace(a.NoteQuoteInput)
	if body == "" && quote == "" {
		return
	}
	itemID := a.ActiveDetail.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		note, err := a.client.CreateItemNote(ctx, itemID, api.ItemNoteInput{
			Quote: quote,
			Note:  body,
			Color: "accent",
		})
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "保存笔记失败："+err.Error()) })
			return
		}
		stats, _ := a.client.GetReaderStats(ctx)
		a.runOnUI(func() {
			a.Stats = stats
			if a.ActiveDetail != nil && a.ActiveDetail.ID == itemID {
				a.ActiveDetail.Notes = append(a.ActiveDetail.Notes, note)
				a.NoteBodyInput = ""
				a.NoteQuoteInput = ""
			}
		})
	}()
}

// RemoveNote deletes a note from the active item.
func (a *App) RemoveNote(noteID int64) {
	if a.client == nil || a.ActiveDetail == nil {
		return
	}
	itemID := a.ActiveDetail.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.DeleteItemNote(ctx, itemID, noteID); err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "删除笔记失败："+err.Error()) })
			return
		}
		stats, statsErr := a.client.GetReaderStats(ctx)
		a.runOnUI(func() {
			if statsErr == nil {
				a.Stats = stats
			}
			if a.ActiveDetail != nil && a.ActiveDetail.ID == itemID {
				out := a.ActiveDetail.Notes[:0]
				for _, n := range a.ActiveDetail.Notes {
					if n.ID != noteID {
						out = append(out, n)
					}
				}
				a.ActiveDetail.Notes = out
			}
		})
	}()
}

// SetFilter updates the active sidebar filter and reloads articles.
func (a *App) SetFilter(f ReaderFilter) {
	a.Filter = f
	a.SaveConfig()
	a.LoadItems(true)
}

// FilterTitle returns a clean Chinese header title for the current filter.
func (a *App) FilterTitle() string {
	switch a.Filter.Type {
	case FilterUnread:
		return "未读文章"
	case FilterStarred:
		return "我的收藏"
	case FilterLater:
		return "稍后阅读"
	case FilterNotes:
		return "我的笔记"
	case FilterRead:
		return "已读历史"
	case FilterSource:
		for _, s := range a.Sources {
			if s.ID == a.Filter.ID {
				return s.Name
			}
		}
		return "订阅源"
	case FilterFolder:
		for _, f := range a.Folders {
			if f.ID == a.Filter.ID {
				return f.Name
			}
		}
		return "分组"
	default:
		return "全部文章"
	}
}

// DefaultConfigPath resolves ~/.config/rill-desktop/config.json (via os.UserConfigDir).
func DefaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "rill-desktop", "config.json")
}
