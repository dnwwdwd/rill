package api

import "fmt"

// Error represents a structured error returned by Rill's REST API.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("%s (%d)", e.Code, e.Status)
}

type apiErrorEnvelope struct {
	Error Error `json:"error"`
}

type PublicHealth struct {
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
}

type AuthConfig struct {
	Mode     string `json:"mode"`
	LoginURL string `json:"login_url,omitempty"`
}

type SessionResponse struct {
	Authenticated bool   `json:"authenticated"`
	CSRFToken     string `json:"csrf_token"`
}

type Folder struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Sort        int    `json:"sort"`
	ParentID    *int64 `json:"parent_id,omitempty"`
	SourceCount int    `json:"source_count"`
}

type Source struct {
	ID                int64   `json:"id"`
	Kind              string  `json:"kind"`
	Name              string  `json:"name"`
	FeedURL           string  `json:"feed_url"`
	SiteURL           *string `json:"site_url,omitempty"`
	FolderID          *int64  `json:"folder_id,omitempty"`
	Enabled           bool    `json:"enabled"`
	RefreshSeconds    int     `json:"refresh_seconds"`
	InitialLimit      int     `json:"initial_limit"`
	FallbackURL       *string `json:"fallback_url,omitempty"`
	LastFetchAt       *string `json:"last_fetch_at,omitempty"`
	LastNewItemAt     *string `json:"last_new_item_at,omitempty"`
	NextFetchAt       string  `json:"next_fetch_at"`
	LastStatus        *string `json:"last_status,omitempty"`
	LastError         *string `json:"last_error,omitempty"`
	FailCount         int     `json:"fail_count"`
	ItemCount         int     `json:"item_count"`
	UnreadCount       int     `json:"unread_count"`
	RetentionDays     int     `json:"retention_days,omitempty"`
	RetentionMaxItems int     `json:"retention_max_items,omitempty"`
	IconURL           *string `json:"icon_url,omitempty"`
	Note              *string `json:"note,omitempty"`
	BackfillMode      string  `json:"backfill_mode,omitempty"`
	FullText          bool    `json:"full_text,omitempty"`
	WatchEnabled      bool    `json:"watch_enabled,omitempty"`
	WatchMode         string  `json:"watch_mode,omitempty"`
	WatchAI           bool    `json:"watch_ai,omitempty"`
	WatchChannelIDs   []int64 `json:"watch_channel_ids,omitempty"`
}

// EffectiveStatus derives Rill's display status for a source row.
func (s Source) EffectiveStatus() string {
	if !s.Enabled {
		return "paused"
	}
	if s.LastStatus != nil && *s.LastStatus == "error" {
		if s.FailCount >= 5 {
			return "error"
		}
		return "warn"
	}
	return "ok"
}

type SourceSummary struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type ItemSummary struct {
	ID                 int64         `json:"id"`
	SourceID           int64         `json:"source_id"`
	Source             SourceSummary `json:"source"`
	Title              string        `json:"title"`
	URL                *string       `json:"url,omitempty"`
	Author             *string       `json:"author,omitempty"`
	RepostAuthor       *string       `json:"repost_author,omitempty"`
	PublishedAt        *string       `json:"published_at,omitempty"`
	PublishedEstimated bool          `json:"published_estimated"`
	Excerpt            string        `json:"excerpt"`
	CoverURL           *string       `json:"cover_url,omitempty"`
	ReadAt             *string       `json:"read_at,omitempty"`
	StarredAt          *string       `json:"starred_at,omitempty"`
	LaterAt            *string       `json:"later_at,omitempty"`
	FetchedAt          string        `json:"fetched_at"`
}

type ItemNote struct {
	ID        int64  `json:"id"`
	ItemID    int64  `json:"item_id"`
	Quote     string `json:"quote"`
	Note      string `json:"note"`
	Color     string `json:"color"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type ItemNoteInput struct {
	Quote string `json:"quote"`
	Note  string `json:"note"`
	Color string `json:"color,omitempty"`
}

type AISummary struct {
	Model       string   `json:"model"`
	GeneratedAt string   `json:"generated_at"`
	Style       string   `json:"style"`
	Points      []string `json:"points"`
}

type Translation struct {
	Title           string `json:"title"`
	TargetLang      string `json:"target_lang"`
	OriginalLang    string `json:"original_lang"`
	Model           string `json:"model"`
	GeneratedAt     string `json:"generated_at"`
	NeedsRetranslate bool  `json:"needs_retranslate"`
	ContentHTML     string `json:"content_html"`
}

type ItemDetail struct {
	ItemSummary
	OriginalTitle          string       `json:"original_title,omitempty"`
	SourceFeedURL          string       `json:"source_feed_url,omitempty"`
	SenderEmail            string       `json:"sender_email,omitempty"`
	EmailImagesAllowed     bool         `json:"email_images_allowed,omitempty"`
	ContentHTML            string       `json:"content_html"`
	ContentText            string       `json:"content_text"`
	AudioURL               string       `json:"audio_url,omitempty"`
	AudioType              string       `json:"audio_type,omitempty"`
	PodcastPositionSeconds float64      `json:"podcast_position_seconds,omitempty"`
	PodcastDurationSeconds float64      `json:"podcast_duration_seconds,omitempty"`
	Summary                *AISummary   `json:"summary,omitempty"`
	Translation            *Translation `json:"translation,omitempty"`
	Notes                  []ItemNote   `json:"notes,omitempty"`
}

type ItemPage struct {
	Items      []ItemSummary `json:"items"`
	NextCursor *string       `json:"next_cursor"`
}

type ReaderStats struct {
	Total   int `json:"total"`
	Unread  int `json:"unread"`
	Starred int `json:"starred"`
	Read    int `json:"read"`
	Hidden  int `json:"hidden"`
	Later   int `json:"later"`
	Notes   int `json:"notes"`
}

type ItemQuery struct {
	FolderID int64
	SourceID int64
	Unread   bool
	Read     bool
	Starred  bool
	Later    bool
	Notes    bool
	Hidden   bool
	Q        string
	Cursor   string
	Sort     string
	Limit    int
}

type ItemStatePatch struct {
	Read    *bool `json:"read,omitempty"`
	Starred *bool `json:"starred,omitempty"`
	Later   *bool `json:"later,omitempty"`
	Hidden  *bool `json:"hidden,omitempty"`
}

type BatchStateResponse struct {
	Updated int     `json:"updated"`
	IDs     []int64 `json:"ids"`
}

type MarkAllReadTarget struct {
	SourceID int64 `json:"source_id,omitempty"`
	FolderID int64 `json:"folder_id,omitempty"`
}

type FetchLog struct {
	ID         int64   `json:"id"`
	StartedAt  string  `json:"started_at"`
	DurationMs *int64  `json:"duration_ms,omitempty"`
	HTTPStatus *int    `json:"http_status,omitempty"`
	Result     string  `json:"result"`
	NewCount   int     `json:"new_count"`
	Error      *string `json:"error,omitempty"`
}

type FeedPaths struct {
	RSS  string `json:"rss"`
	Atom string `json:"atom"`
	JSON string `json:"json"`
}

type SourceHealth struct {
	Source          Source     `json:"source"`
	Logs            []FetchLog `json:"logs"`
	Trend           []int      `json:"trend"`
	FeedTokenMasked string     `json:"feed_token_masked"`
	FeedPaths       FeedPaths  `json:"feed_paths"`
}

type FeedCandidate struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Format string `json:"format"`
}

type ResolveCandidate struct {
	Platform     string  `json:"platform"`
	Kind         string  `json:"kind"`
	Name         string  `json:"name"`
	FeedURL      string  `json:"feed_url"`
	SiteURL      *string `json:"site_url,omitempty"`
	IconURL      *string `json:"icon_url,omitempty"`
	IconProxyURL *string `json:"icon_proxy_url,omitempty"`
	Note         string  `json:"note,omitempty"`
	Partial      bool    `json:"partial,omitempty"`
}

type CreatorSearchCandidate struct {
	Platform         string  `json:"platform"`
	Kind             string  `json:"kind"`
	Name             string  `json:"name"`
	Handle           string  `json:"handle,omitempty"`
	FeedURL          string  `json:"feed_url"`
	SiteURL          *string `json:"site_url,omitempty"`
	IconURL          *string `json:"icon_url,omitempty"`
	IconProxyURL     *string `json:"icon_proxy_url,omitempty"`
	Note             string  `json:"note,omitempty"`
	Match            string  `json:"match,omitempty"`
	Source           string  `json:"source,omitempty"`
	Partial          bool    `json:"partial,omitempty"`
	ExistingSourceID int64   `json:"existing_source_id,omitempty"`
}

type CreatorSearchPlatformStatus struct {
	Platform string `json:"platform"`
	Label    string `json:"label"`
	Status   string `json:"status"`
	Count    int    `json:"count"`
	Error    string `json:"error,omitempty"`
}

type CreatorSearchResponse struct {
	Query      string                        `json:"query"`
	Candidates []CreatorSearchCandidate      `json:"candidates"`
	Platforms  []CreatorSearchPlatformStatus `json:"platforms"`
}

type SourceInput struct {
	Kind              string  `json:"kind"`
	Name              string  `json:"name"`
	FeedURL           string  `json:"feed_url"`
	Handle            string  `json:"handle,omitempty"`
	SiteURL           *string `json:"site_url,omitempty"`
	FolderID          *int64  `json:"folder_id"`
	RefreshSeconds    int     `json:"refresh_seconds,omitempty"`
	InitialLimit      int     `json:"initial_limit,omitempty"`
	FallbackURL       *string `json:"fallback_url,omitempty"`
	IconURL           *string `json:"icon_url,omitempty"`
	Note              *string `json:"note,omitempty"`
	RetentionDays     int     `json:"retention_days,omitempty"`
	RetentionMaxItems int     `json:"retention_max_items,omitempty"`
	BackfillMode      string  `json:"backfill_mode,omitempty"`
	FullText          bool    `json:"full_text,omitempty"`
	WatchEnabled      bool    `json:"watch_enabled,omitempty"`
	WatchMode         string  `json:"watch_mode,omitempty"`
	WatchAI           bool    `json:"watch_ai,omitempty"`
	WatchChannelIDs   []int64 `json:"watch_channel_ids,omitempty"`
}

type SourcePatch struct {
	Name              *string `json:"name,omitempty"`
	FeedURL           *string `json:"feed_url,omitempty"`
	FolderID          *int64  `json:"folder_id"`
	HasFolderID       bool    `json:"-"`
	RefreshSeconds    *int    `json:"refresh_seconds,omitempty"`
	FallbackURL       *string `json:"fallback_url,omitempty"`
	Enabled           *bool   `json:"enabled,omitempty"`
	RetentionDays     *int    `json:"retention_days,omitempty"`
	RetentionMaxItems *int    `json:"retention_max_items,omitempty"`
	BackfillMode      *string `json:"backfill_mode,omitempty"`
	FullText          *bool   `json:"full_text,omitempty"`
	WatchEnabled      *bool   `json:"watch_enabled,omitempty"`
	WatchMode         *string `json:"watch_mode,omitempty"`
	WatchAI           *bool   `json:"watch_ai,omitempty"`
	WatchChannelIDs   []int64 `json:"watch_channel_ids,omitempty"`
}

type SourceBatchError struct {
	Index            int    `json:"index"`
	Name             string `json:"name,omitempty"`
	FeedURL          string `json:"feed_url,omitempty"`
	Code             string `json:"code"`
	Message          string `json:"message"`
	ExistingSourceID int64  `json:"existing_source_id,omitempty"`
}

type SourceBatchCreateResponse struct {
	Created []Source           `json:"created"`
	Errors  []SourceBatchError `json:"errors"`
}

type SavedView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	SourceID   *int64 `json:"source_id,omitempty"`
	FolderID   *int64 `json:"folder_id,omitempty"`
	Query      string `json:"query,omitempty"`
	ReadFilter string `json:"read_filter,omitempty"`
}

type AIPromptSettings struct {
	SummaryBullets string `json:"summary_bullets"`
	SummaryOne     string `json:"summary_one"`
	DigestBatch    string `json:"digest_batch"`
	DigestMerge    string `json:"digest_merge"`
}

type ReaderSettings struct {
	FontSize         int         `json:"font_size"`
	LineWidth        int         `json:"line_width"`
	LineHeight       float64     `json:"line_height"`
	Theme            string      `json:"theme"`
	Accent           string      `json:"accent"`
	AutoRead         bool        `json:"auto_read"`
	RememberPosition bool        `json:"remember_position"`
	RailWidth        int         `json:"rail_width"`
	ListWidth        int         `json:"list_width"`
	Views            []SavedView `json:"views"`
	PinnedSources    []int64     `json:"pinned_sources"`
}

type AISettings struct {
	Enabled        bool             `json:"enabled"`
	BaseURL        string           `json:"base_url"`
	Model          string           `json:"model"`
	APIKeySet      bool             `json:"api_key_set"`
	SummaryStyle   string           `json:"summary_style"`
	TargetLang     string           `json:"target_lang"`
	DailyLimit     int              `json:"daily_limit"`
	UsedToday      int              `json:"used_today"`
	TokensMonth    int              `json:"tokens_month"`
	Consent        bool             `json:"consent"`
	Prompts        AIPromptSettings `json:"prompts"`
	PromptDefaults AIPromptSettings `json:"prompt_defaults"`
}

type WechatSettings struct {
	Enabled         bool `json:"enabled"`
	WeReadConnected bool `json:"weread_connected"`
	WeReadCanRenew  bool `json:"weread_can_renew,omitempty"`
}

type BackupSettings struct {
	Daily        bool    `json:"daily"`
	Keep         int     `json:"keep"`
	LastBackupAt *string `json:"last_backup_at,omitempty"`
}

type FeedSettings struct {
	TokenMasked string `json:"token_masked"`
}

type SecuritySettings struct {
	LastLoginAt      *string `json:"last_login_at,omitempty"`
	SessionExpiresAt *string `json:"session_expires_at,omitempty"`
	Account          string  `json:"account,omitempty"`
}

type MCPSettings struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
}

type EmailAccount struct {
	ID                  string `json:"id"`
	Host                string `json:"host"`
	Port                int    `json:"port"`
	Username            string `json:"username"`
	PollIntervalMinutes int    `json:"poll_interval_minutes"`
	SyncLimit           int    `json:"sync_limit"`
	FolderID            *int64 `json:"folder_id"`
	PasswordSet         bool   `json:"password_set"`
}

type EmailSettings struct {
	Enabled           bool           `json:"enabled"`
	BlockRemoteImages bool           `json:"block_remote_images"`
	TrustedSenders    []string       `json:"trusted_senders"`
	Accounts          []EmailAccount `json:"accounts"`
}

type Settings struct {
	Reader   ReaderSettings   `json:"reader"`
	AI       AISettings       `json:"ai"`
	Wechat   WechatSettings   `json:"wechat"`
	Backup   BackupSettings   `json:"backup"`
	Feed     FeedSettings     `json:"feed"`
	Security SecuritySettings `json:"security"`
	MCP      MCPSettings      `json:"mcp"`
	Email    EmailSettings    `json:"email"`
}

type AITestResponse struct {
	OK        bool `json:"ok"`
	LatencyMs int  `json:"latency_ms"`
}

type EmailTestInput struct {
	AccountID string `json:"account_id,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
}

type EmailTestResponse struct {
	OK        bool     `json:"ok"`
	Mailboxes []string `json:"mailboxes"`
}

type PushChannel struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	URLMasked  string `json:"url_masked"`
	HasSecret  bool   `json:"has_secret"`
	Enabled    bool   `json:"enabled"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type PushChannelInput struct {
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	URL     string  `json:"url,omitempty"`
	Secret  *string `json:"secret,omitempty"`
	Enabled bool    `json:"enabled"`
}

type DigestRule struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Scope         []any   `json:"scope"`
	Period        string  `json:"period"`
	RunAtLocal    string  `json:"run_at_local"`
	Weekday       int     `json:"weekday,omitempty"`
	OnlyUnread    bool    `json:"only_unread"`
	PushWhenEmpty bool    `json:"push_when_empty"`
	Enabled       bool    `json:"enabled"`
	ChannelIDs    []int64 `json:"channel_ids"`
	LastRunAt     *string `json:"last_run_at,omitempty"`
	NextRunAt     *string `json:"next_run_at,omitempty"`
}

type DigestReport struct {
	ID         int64   `json:"id"`
	RuleID     int64   `json:"rule_id"`
	RuleName   string  `json:"rule_name"`
	ItemCount  int     `json:"item_count"`
	Status     string  `json:"status"`
	ContentMD  string  `json:"content_md"`
	PushStatus string  `json:"push_status"`
	PushError  *string `json:"push_error,omitempty"`
	CreatedAt  string  `json:"created_at"`
}

type FilterRule struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Pattern    string `json:"pattern"`
	IsRegex    bool   `json:"is_regex"`
	MatchField string `json:"match_field"`
	Action     string `json:"action"`
	Scope      []any  `json:"scope"`
	Enabled    bool   `json:"enabled"`
	HitCount   int    `json:"hit_count"`
}

type DigestRuleInput struct {
	Name          string  `json:"name"`
	Scope         []any   `json:"scope"`
	Period        string  `json:"period"`
	RunAtLocal    string  `json:"run_at_local"`
	Weekday       *int    `json:"weekday,omitempty"`
	OnlyUnread    *bool   `json:"only_unread,omitempty"`
	PushWhenEmpty *bool   `json:"push_when_empty,omitempty"`
	Enabled       *bool   `json:"enabled,omitempty"`
	ChannelIDs    []int64 `json:"channel_ids,omitempty"`
}

type FilterRuleInput struct {
	Name       string `json:"name"`
	Pattern    string `json:"pattern"`
	IsRegex    bool   `json:"is_regex"`
	MatchField string `json:"match_field"`
	Action     string `json:"action"`
	Scope      []any  `json:"scope"`
	Enabled    *bool  `json:"enabled,omitempty"`
}

type MCPToken struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Masked     string  `json:"masked"`
	Enabled    bool    `json:"enabled"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at,omitempty"`
}

type MCPTokenCreated struct {
	MCPToken
	Token string `json:"token"`
}

type OpmlImportResult struct {
	Imported int `json:"imported"`
	Skipped  []struct {
		URL    string `json:"url"`
		Reason string `json:"reason"`
	} `json:"skipped"`
}

type WechatQRCode struct {
	QRCode string `json:"qrcode"`
}

type WeReadScanStatus struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
	QRCode  string `json:"qrcode,omitempty"`
}

type WechatAccount struct {
	FakeID string `json:"fake_id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	Alias  string `json:"alias,omitempty"`
}

// CreateWechatOptions carries the optional source configuration exposed by the
// add-source dialog. Zero values fall back to backend defaults, and WeRead
// clamps refresh intervals below 30 minutes server-side.
type CreateWechatOptions struct {
	RefreshSeconds    int
	RetentionDays     int
	RetentionMaxItems int
}

type SummaryStreamEvent struct {
	Type    string     `json:"type"`
	Text    string     `json:"text,omitempty"`
	Summary *AISummary `json:"summary,omitempty"`
	Code    string     `json:"code,omitempty"`
	Message string     `json:"message,omitempty"`
}

type TranslationStreamEvent struct {
	Type        string       `json:"type"`
	Title       string       `json:"title,omitempty"`
	Index       int          `json:"index,omitempty"`
	Text        string       `json:"text,omitempty"`
	Done        int          `json:"done,omitempty"`
	Total       int          `json:"total,omitempty"`
	Translation *Translation `json:"translation,omitempty"`
	Code        string       `json:"code,omitempty"`
	Message     string       `json:"message,omitempty"`
}
