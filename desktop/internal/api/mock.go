package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// MockClient provides an in-memory Rill backend for offline preview and UI testing.
type MockClient struct {
	mu           sync.Mutex
	folders      []Folder
	sources      []Source
	items        []ItemDetail
	settings     Settings
	channels     []PushChannel
	digestRules  []DigestRule
	digestReport []DigestReport
	filterRules  []FilterRule
	mcpTokens    []MCPToken
	wereadPolls  int
	nextID       int64
}

func strPtr(s string) *string { return &s }
func int64Ptr(v int64) *int64 { return &v }

// NewMockClient creates a seeded offline demo backend.
func NewMockClient() *MockClient {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }

	folders := []Folder{
		{ID: 1, Name: "技术与工程", Sort: 1, SourceCount: 3},
		{ID: 2, Name: "产品与设计", Sort: 2, SourceCount: 2},
		{ID: 3, Name: "资讯与动态", Sort: 3, SourceCount: 2},
	}

	sources := []Source{
		{
			ID: 1, Kind: "rss", Name: "少数派", FeedURL: "https://sspai.com/feed",
			SiteURL: strPtr("https://sspai.com"), FolderID: int64Ptr(1), Enabled: true,
			RefreshSeconds: 1800, InitialLimit: 20, LastFetchAt: strPtr(ts(-5 * time.Minute)),
			NextFetchAt: ts(25 * time.Minute), LastStatus: strPtr("ok"), ItemCount: 4, UnreadCount: 2,
			WatchEnabled: true, WatchMode: "batch", WatchAI: true,
		},
		{
			ID: 2, Kind: "rss", Name: "阮一峰的网络日志", FeedURL: "https://www.ruanyifeng.com/blog/atom.xml",
			SiteURL: strPtr("https://www.ruanyifeng.com"), FolderID: int64Ptr(1), Enabled: true,
			RefreshSeconds: 3600, InitialLimit: 20, LastFetchAt: strPtr(ts(-18 * time.Minute)),
			NextFetchAt: ts(42 * time.Minute), LastStatus: strPtr("ok"), ItemCount: 2, UnreadCount: 1,
		},
		{
			ID: 3, Kind: "x", Name: "dotey", FeedURL: "https://api.fxtwitter.com/dotey/feed.xml",
			SiteURL: strPtr("https://x.com/dotey"), FolderID: int64Ptr(3), Enabled: true,
			RefreshSeconds: 1800, InitialLimit: 20, LastFetchAt: strPtr(ts(-11 * time.Minute)),
			NextFetchAt: ts(19 * time.Minute), LastStatus: strPtr("ok"), ItemCount: 2, UnreadCount: 1,
			WatchEnabled: true, WatchMode: "each",
		},
		{
			ID: 4, Kind: "wechat", Name: "晚点 LatePost", FeedURL: "weread://mp/latepost",
			SiteURL: strPtr("https://mp.weixin.qq.com"), FolderID: int64Ptr(3), Enabled: true,
			RefreshSeconds: 3600, InitialLimit: 20, LastFetchAt: strPtr(ts(-35 * time.Minute)),
			NextFetchAt: ts(25 * time.Minute), LastStatus: strPtr("ok"), ItemCount: 1, UnreadCount: 1,
		},
		{
			ID: 5, Kind: "rss", Name: "Onevra 设计周刊", FeedURL: "https://oneo.me/feed.xml",
			SiteURL: strPtr("https://oneo.me"), FolderID: int64Ptr(2), Enabled: true,
			RefreshSeconds: 3600, InitialLimit: 20, LastFetchAt: strPtr(ts(-45 * time.Minute)),
			NextFetchAt: ts(15 * time.Minute), LastStatus: strPtr("ok"), ItemCount: 1, UnreadCount: 1,
		},
		{
			ID: 6, Kind: "rss", Name: "Newsletter 邮箱同步", FeedURL: "imap://demo@qq.com",
			FolderID: int64Ptr(2), Enabled: true, RefreshSeconds: 900, InitialLimit: 20,
			LastFetchAt: strPtr(ts(-9 * time.Minute)), NextFetchAt: ts(6 * time.Minute),
			LastStatus: strPtr("warn"), LastError: strPtr("IMAP 连接偶发超时，已自动重试"), FailCount: 1,
			ItemCount: 1, UnreadCount: 1,
		},
	}

	demoImage1 := "data:image/svg+xml;utf8," + strings.ReplaceAll(`<svg xmlns="http://www.w3.org/2000/svg" width="960" height="540" viewBox="0 0 960 540"><rect width="960" height="540" fill="#eaedfe"/><rect x="64" y="64" width="832" height="412" rx="20" fill="#ffffff" stroke="#c9cdc7"/><text x="112" y="210" font-family="sans-serif" font-size="38" fill="#171a18">Rill 原生桌面端阅读排版示意</text><text x="112" y="274" font-family="sans-serif" font-size="22" fill="#4c5ee8">点击正文图片可进入应用内预览 · 支持缩放与左右切换</text></svg>`, "#", "%23")
	demoImage2 := "data:image/svg+xml;utf8," + strings.ReplaceAll(`<svg xmlns="http://www.w3.org/2000/svg" width="960" height="540" viewBox="0 0 960 540"><rect width="960" height="540" fill="#f3f3f0"/><circle cx="480" cy="270" r="140" fill="#5b6cf0" opacity="0.16"/><circle cx="480" cy="270" r="88" fill="#4c5ee8"/><text x="480" y="280" text-anchor="middle" font-family="sans-serif" font-size="28" fill="#ffffff">Rill Desktop</text></svg>`, "#", "%23")

	items := []ItemDetail{
		{
			ItemSummary: ItemSummary{
				ID: 101, SourceID: 1, Source: SourceSummary{ID: 1, Name: "少数派", Kind: "rss"},
				Title: "用 MyGo 与 Onevra 重构原生阅读器：三栏质感与排版细节", URL: strPtr("https://sspai.com/post/demo-101"),
				Author: strPtr("Rill 编辑部"), PublishedAt: strPtr(ts(-12 * time.Minute)),
				Excerpt: "当 Web 阅读器把黑白纸页与克制的强调色打磨成熟后，原生桌面端可以进一步去掉浏览器边框，把毛玻璃侧栏、快捷键与混合 WebView 正文结合在一起。",
				FetchedAt: ts(-10 * time.Minute),
			},
			ContentHTML: fmt.Sprintf(`<article><p>当阅读器脱离浏览器标签页与地址栏的挤压，桌面端的空间利用率会立刻提升一个台阶。</p><h2>为什么采用原生壳 + WebView 混合排版</h2><p>左侧订阅源树、中栏文章列表、命令面板与设置页使用 <strong>Onevra</strong> 原生控件绘制，获得零延迟切换与系统级毛玻璃材质；右栏正文保留标准 HTML/CSS 阅读引擎，同时支持图片应用内缩放预览。</p><figure><img src="%s" alt="Rill 原生桌面排版示意"/><figcaption>图 1：三栏原生外壳与衬线正文排版</figcaption></figure><blockquote><p>克制的工具型应用，应该让内容成为唯一的焦点。</p></blockquote><figure><img src="%s" alt="Rill 强调色视觉规范"/><figcaption>图 2：黑白纸页与强调色印记</figcaption></figure><pre><code>GOTOOLCHAIN=auto go run .</code></pre></article>`, demoImage1, demoImage2),
			ContentText: "当阅读器脱离浏览器标签页与地址栏的挤压，桌面端的空间利用率会立刻提升一个台阶。克制的工具型应用，应该让内容成为唯一的焦点。",
			Summary: &AISummary{
				Model: "gpt-4o-mini", GeneratedAt: ts(-5 * time.Minute), Style: "bullets",
				Points: []string{
					"Onevra 原生侧栏与分栏负责高速导航、命令面板与设置管理",
					"混合 WebView 完整继承黑白纸页排版、邮件过滤与图片预览",
					"三栏宽度与视图滚动锚点在本地独立持久化",
				},
			},
			Notes: []ItemNote{
				{ID: 1, ItemID: 101, Quote: "克制的工具型应用，应该让内容成为唯一的焦点。", Note: "核心设计原则", Color: "blue", CreatedAt: ts(-3 * time.Minute), UpdatedAt: ts(-3 * time.Minute)},
			},
		},
		{
			ItemSummary: ItemSummary{
				ID: 102, SourceID: 3, Source: SourceSummary{ID: 3, Name: "dotey", Kind: "x"},
				Title: "关于本地优先客户端与同步状态机的一些工程思考", URL: strPtr("https://x.com/dotey/status/102"),
				Author: strPtr("@dotey"), RepostAuthor: strPtr("karpathy"), PublishedAt: strPtr(ts(-42 * time.Minute)),
				Excerpt: "把状态变更拆成乐观更新 + 失败回滚，界面就会立刻跟手；真正的复杂度在于后台切换视图时的取消与并发控制。",
				FetchedAt: ts(-40 * time.Minute), StarredAt: strPtr(ts(-30 * time.Minute)),
			},
			ContentHTML: `<article><p>把状态变更拆成乐观更新 + 失败回滚，界面就会立刻跟手；真正的复杂度在于后台切换视图时的取消与并发控制。</p><p>在 Go 桌面应用里，所有后台 HTTP 请求都不应该阻塞 UI 线程，而是在完成后通过 <code>Window.Update</code> 安全刷新视图。</p></article>`,
			ContentText: "把状态变更拆成乐观更新 + 失败回滚，界面就会立刻跟手。",
		},
		{
			ItemSummary: ItemSummary{
				ID: 103, SourceID: 4, Source: SourceSummary{ID: 4, Name: "晚点 LatePost", Kind: "wechat"},
				Title: "深度：下一代个人知识库与信息流订阅的收敛趋势", URL: strPtr("https://mp.weixin.qq.com/s/demo-103"),
				Author: strPtr("晚点团队"), PublishedAt: strPtr(ts(-2 * time.Hour)),
				Excerpt: "算法推荐让人焦虑，而主动订阅加上轻量级 AI 摘要，正在重新成为高频信息工作者的标准配置。",
				FetchedAt: ts(-2 * time.Hour), LaterAt: strPtr(ts(-90 * time.Minute)),
			},
			ContentHTML: `<article><p>算法推荐让人焦虑，而主动订阅加上轻量级 AI 摘要，正在重新成为高频信息工作者的标准配置。</p><h2>统一入口的价值</h2><p>把 RSS、X、公众号、播客与 Newsletter 收拢到同一个阅读器后，信息不再散落在五个不同的 App 里。</p></article>`,
			ContentText: "算法推荐让人焦虑，而主动订阅加上轻量级 AI 摘要，正在重新成为高频信息工作者的标准配置。",
		},
		{
			ItemSummary: ItemSummary{
				ID: 104, SourceID: 2, Source: SourceSummary{ID: 2, Name: "阮一峰的网络日志", Kind: "rss"},
				Title: "科技爱好者周刊（第 380 期）：纯 Go 桌面应用的复兴", URL: strPtr("https://www.ruanyifeng.com/blog/demo-104.html"),
				Author: strPtr("阮一峰"), PublishedAt: strPtr(ts(-5 * time.Hour)),
				Excerpt: "随着轻量级原生渲染框架的成熟，用 Go 直接编写低内存、无 Node 运行时依赖的跨平台桌面软件正在流行。",
				FetchedAt: ts(-5 * time.Hour),
			},
			ContentHTML: `<article><p>随着轻量级原生渲染框架的成熟，用 Go 直接编写低内存、无 Node 运行时依赖的跨平台桌面软件正在流行。</p><ul><li>单个二进制启动快、内存占用低</li><li>直接调用系统原生窗口与 WebView</li><li>与后端共享同一套强类型模型</li></ul></article>`,
			ContentText: "随着轻量级原生渲染框架的成熟，用 Go 直接编写低内存桌面软件正在流行。",
		},
		{
			ItemSummary: ItemSummary{
				ID: 105, SourceID: 5, Source: SourceSummary{ID: 5, Name: "Onevra 设计周刊", Kind: "rss"},
				Title: "Designing Calm Desktop Tools with Native Vibrancy", URL: strPtr("https://oneo.me/posts/105"),
				Author: strPtr("Oneo"), PublishedAt: strPtr(ts(-8 * time.Hour)),
				Excerpt: "Restrained borders, clear visual hierarchy, and keyboard-first navigation define calm desktop tools.",
				FetchedAt: ts(-8 * time.Hour),
			},
			ContentHTML: `<article><p>Restrained borders, clear visual hierarchy, and keyboard-first navigation define calm desktop tools.</p><p>Focus mode should strip away everything except the prose and a gentle exit affordance.</p></article>`,
			ContentText: "Restrained borders, clear visual hierarchy, and keyboard-first navigation define calm desktop tools.",
		},
		{
			ItemSummary: ItemSummary{
				ID: 106, SourceID: 6, Source: SourceSummary{ID: 6, Name: "Newsletter 邮箱同步", Kind: "rss"},
				Title: "Weekly Engineering Digest #42", URL: nil,
				Author: strPtr("digest@substack.com"), PublishedAt: strPtr(ts(-12 * time.Hour)),
				Excerpt: "This week: SQLite WAL tuning, IMAP BODY.PEEK incremental sync, and clean newsletter typography.",
				FetchedAt: ts(-12 * time.Hour),
			},
			SourceFeedURL: "imap://demo@qq.com",
			SenderEmail:   "digest@substack.com",
			ContentHTML:   `<article><p>This week in engineering:</p><p><img data-remote-src="https://example.com/banner.png" alt="Newsletter Banner"/></p><p>Remote email images stay blocked until you click "显示图片" or trust the sender.</p></article>`,
			ContentText:   "This week: SQLite WAL tuning, IMAP BODY.PEEK incremental sync, and clean newsletter typography.",
		},
		{
			ItemSummary: ItemSummary{
				ID: 107, SourceID: 1, Source: SourceSummary{ID: 1, Name: "少数派", Kind: "rss"},
				Title: "播客：聊聊独立开发与工具审美", URL: strPtr("https://sspai.com/post/demo-107"),
				Author: strPtr("少数派播客"), PublishedAt: strPtr(ts(-24 * time.Hour)),
				Excerpt: "一期关于桌面工具审美与减法设计的对谈，已读演示条目。",
				FetchedAt: ts(-24 * time.Hour), ReadAt: strPtr(ts(-20 * time.Hour)),
			},
			AudioURL:               "https://example.com/podcast.mp3",
			AudioType:              "audio/mpeg",
			PodcastPositionSeconds: 425,
			PodcastDurationSeconds: 1860,
			ContentHTML:            `<article><p>本期节目聊了独立开发中的产品边界、审美克制与单兵工程效率。</p></article>`,
			ContentText:            "本期节目聊了独立开发中的产品边界、审美克制与单兵工程效率。",
		},
	}

	settings := Settings{
		Reader: ReaderSettings{
			FontSize: 18, LineWidth: 680, LineHeight: 1.85,
			Theme: "system", Accent: "blue", AutoRead: true, RememberPosition: true,
			RailWidth: 240, ListWidth: 380,
			PinnedSources: []int64{1, 3},
			Views: []SavedView{
				{ID: "v1", Name: "技术未读", Type: "folder", FolderID: int64Ptr(1), ReadFilter: "unread"},
			},
		},
		AI: AISettings{
			Enabled: true, BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini",
			APIKeySet: true, SummaryStyle: "bullets", TargetLang: "zh-CN", DailyLimit: 50, UsedToday: 3,
			Prompts: AIPromptSettings{},
			PromptDefaults: AIPromptSettings{
				SummaryBullets: "提炼 3–5 条核心结论，每条不超过 30 字。",
				SummaryOne:     "用一句话概括文章核心观点。",
				DigestBatch:    "按主题聚类总结本批文章。",
				DigestMerge:    "合并各批摘要并生成简洁导读。",
			},
		},
		Wechat: WechatSettings{Enabled: true, WeReadConnected: true, WeReadCanRenew: true},
		Backup: BackupSettings{Daily: true, Keep: 7, LastBackupAt: strPtr(ts(-6 * time.Hour))},
		Feed:   FeedSettings{TokenMasked: "rill_••••••••3f9a"},
		Security: SecuritySettings{
			Account:          "demo-user (演示模式)",
			LastLoginAt:      strPtr(ts(-2 * time.Hour)),
			SessionExpiresAt: strPtr(ts(168 * time.Hour)),
		},
		MCP: MCPSettings{Enabled: true, Endpoint: "https://rill.burgercat.heiyu.space/mcp"},
		Email: EmailSettings{
			Enabled: true, BlockRemoteImages: true,
			TrustedSenders: []string{"trusted@example.com"},
			Accounts: []EmailAccount{
				{ID: "qq-main", Host: "imap.qq.com", Port: 993, Username: "demo@qq.com", PollIntervalMinutes: 15, SyncLimit: 60, FolderID: int64Ptr(2), PasswordSet: true},
			},
		},
	}

	m := &MockClient{
		folders:  folders,
		sources:  sources,
		items:    items,
		settings: settings,
		channels: []PushChannel{
			{ID: 1, Name: "飞书订阅提醒", Kind: "feishu", URLMasked: "https://open.feishu.cn/••••••", HasSecret: true, Enabled: true, CreatedAt: ts(-72 * time.Hour), UpdatedAt: ts(-24 * time.Hour)},
		},
		digestRules: []DigestRule{
			{ID: 1, Name: "每日晨报", Period: "daily", RunAtLocal: "08:30", OnlyUnread: true, Enabled: true, ChannelIDs: []int64{1}, NextRunAt: strPtr(ts(12 * time.Hour))},
		},
		filterRules: []FilterRule{
			{ID: 1, Name: "过滤推广", Pattern: "限时特惠|推广", IsRegex: true, MatchField: "title", Action: "hide", Enabled: true, HitCount: 4},
		},
		mcpTokens: []MCPToken{
			{ID: 1, Name: "Claude Desktop", Masked: "mcp_••••8c21", Enabled: true, CreatedAt: ts(-48 * time.Hour)},
		},
		nextID: 1000,
	}
	m.recomputeUnreadLocked()
	return m
}

func (m *MockClient) BaseURL() string                         { return "demo://local" }
func (m *MockClient) IsDemo() bool                            { return true }
func (m *MockClient) SetCookies([]*http.Cookie) error         { return nil }
func (m *MockClient) GetPublicHealth(context.Context) (PublicHealth, error) {
	return PublicHealth{OK: true, Version: "demo"}, nil
}
func (m *MockClient) GetAuthConfig(context.Context) (AuthConfig, error) {
	return AuthConfig{Mode: "oidc"}, nil
}
func (m *MockClient) GetSession(context.Context) (SessionResponse, error) {
	return SessionResponse{Authenticated: true, CSRFToken: "demo-csrf"}, nil
}
func (m *MockClient) Logout(context.Context) error { return nil }

func (m *MockClient) recomputeUnreadLocked() {
	counts := map[int64]int{}
	totals := map[int64]int{}
	for _, it := range m.items {
		totals[it.SourceID]++
		if it.ReadAt == nil {
			counts[it.SourceID]++
		}
	}
	for i := range m.sources {
		m.sources[i].UnreadCount = counts[m.sources[i].ID]
		m.sources[i].ItemCount = totals[m.sources[i].ID]
	}
}

func (m *MockClient) GetFolders(context.Context) ([]Folder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]Folder(nil), m.folders...)
	return out, nil
}

func (m *MockClient) CreateFolder(_ context.Context, name string, parentID *int64) (Folder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	f := Folder{ID: m.nextID, Name: name, ParentID: parentID, Sort: len(m.folders) + 1}
	m.folders = append(m.folders, f)
	return f, nil
}

func (m *MockClient) UpdateFolder(_ context.Context, id int64, name string, parentID *int64, sortOrder *int) (Folder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.folders {
		if m.folders[i].ID == id {
			if name != "" {
				m.folders[i].Name = name
			}
			m.folders[i].ParentID = parentID
			if sortOrder != nil {
				m.folders[i].Sort = *sortOrder
			}
			return m.folders[i], nil
		}
	}
	return Folder{}, &Error{Status: 404, Code: "not_found", Message: "分组不存在"}
}

func (m *MockClient) DeleteFolder(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	filtered := m.folders[:0]
	for _, f := range m.folders {
		if f.ID != id {
			filtered = append(filtered, f)
		}
	}
	m.folders = filtered
	for i := range m.sources {
		if m.sources[i].FolderID != nil && *m.sources[i].FolderID == id {
			m.sources[i].FolderID = nil
		}
	}
	return nil
}

func (m *MockClient) ExportOPML(context.Context, *int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><opml version="2.0"><head><title>Rill Subscriptions</title></head><body>`)
	for _, s := range m.sources {
		b.WriteString(fmt.Sprintf(`<outline text="%s" title="%s" type="rss" xmlUrl="%s"/>`, s.Name, s.Name, s.FeedURL))
	}
	b.WriteString(`</body></opml>`)
	return b.String(), nil
}

func (m *MockClient) ImportOPML(context.Context, string, []byte, *int64) (OpmlImportResult, error) {
	return OpmlImportResult{Imported: 1}, nil
}

func (m *MockClient) GetSources(context.Context) ([]Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recomputeUnreadLocked()
	return append([]Source(nil), m.sources...), nil
}

func (m *MockClient) GetSourceHealth(_ context.Context, id int64) (SourceHealth, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sources {
		if s.ID == id {
			return SourceHealth{
				Source: s,
				Trend:  []int{2, 4, 3, 5, 1, 6, 3},
				Logs: []FetchLog{
					{ID: 1, StartedAt: time.Now().Add(-10 * time.Minute).Format(time.RFC3339), Result: "ok", NewCount: 2},
				},
				FeedTokenMasked: "src_••••91ac",
				FeedPaths:       FeedPaths{RSS: fmt.Sprintf("/feed/%d/token.xml", id)},
			}, nil
		}
	}
	return SourceHealth{}, &Error{Status: 404, Code: "not_found", Message: "订阅源不存在"}
}

func (m *MockClient) RefreshSource(_ context.Context, id int64) (Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	for i := range m.sources {
		if m.sources[i].ID == id {
			m.sources[i].LastFetchAt = &nowStr
			m.sources[i].LastStatus = strPtr("ok")
			m.sources[i].LastError = nil
			m.sources[i].FailCount = 0
			return m.sources[i], nil
		}
	}
	return Source{}, &Error{Status: 404, Code: "not_found", Message: "订阅源不存在"}
}

func (m *MockClient) SwitchSourceFallback(ctx context.Context, id int64) (Source, error) {
	return m.RefreshSource(ctx, id)
}

func (m *MockClient) UpdateSource(_ context.Context, id int64, patch SourcePatch) (Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.sources {
		if m.sources[i].ID == id {
			if patch.Name != nil {
				m.sources[i].Name = *patch.Name
			}
			if patch.FeedURL != nil {
				m.sources[i].FeedURL = *patch.FeedURL
			}
			if patch.HasFolderID {
				m.sources[i].FolderID = patch.FolderID
			}
			if patch.Enabled != nil {
				m.sources[i].Enabled = *patch.Enabled
			}
			if patch.RefreshSeconds != nil {
				m.sources[i].RefreshSeconds = *patch.RefreshSeconds
			}
			if patch.WatchEnabled != nil {
				m.sources[i].WatchEnabled = *patch.WatchEnabled
			}
			if patch.WatchMode != nil {
				m.sources[i].WatchMode = *patch.WatchMode
			}
			if patch.WatchAI != nil {
				m.sources[i].WatchAI = *patch.WatchAI
			}
			if patch.FullText != nil {
				m.sources[i].FullText = *patch.FullText
			}
			return m.sources[i], nil
		}
	}
	return Source{}, &Error{Status: 404, Code: "not_found", Message: "订阅源不存在"}
}

func (m *MockClient) CreateSource(_ context.Context, input SourceInput) (Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = input.FeedURL
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	refresh := 1800
	if input.RefreshSeconds > 0 {
		refresh = input.RefreshSeconds
	}
	s := Source{
		ID: m.nextID, Kind: input.Kind, Name: name, FeedURL: input.FeedURL,
		SiteURL: input.SiteURL, FolderID: input.FolderID, Enabled: true,
		RefreshSeconds: refresh, InitialLimit: 20, LastFetchAt: &nowStr,
		NextFetchAt: nowStr, LastStatus: strPtr("ok"),
	}
	m.sources = append(m.sources, s)
	return s, nil
}

func (m *MockClient) DeleteSource(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.sources[:0]
	for _, s := range m.sources {
		if s.ID != id {
			out = append(out, s)
		}
	}
	m.sources = out
	items := m.items[:0]
	for _, it := range m.items {
		if it.SourceID != id {
			items = append(items, it)
		}
	}
	m.items = items
	return nil
}

func (m *MockClient) DiscoverFeed(_ context.Context, rawURL string) ([]FeedCandidate, error) {
	return []FeedCandidate{{Title: rawURL, URL: rawURL, Format: "RSS 2.0"}}, nil
}

func (m *MockClient) ResolveSource(_ context.Context, input string) ([]ResolveCandidate, error) {
	clean := strings.TrimSpace(input)
	if strings.HasPrefix(clean, "@") {
		handle := strings.TrimPrefix(clean, "@")
		return []ResolveCandidate{{
			Platform: "x", Kind: "x", Name: "@" + handle,
			FeedURL: fmt.Sprintf("https://api.fxtwitter.com/%s/feed.xml", handle),
		}}, nil
	}
	return []ResolveCandidate{{
		Platform: "rss", Kind: "rss", Name: clean, FeedURL: clean,
	}}, nil
}

func (m *MockClient) SearchCreators(_ context.Context, query string, _ []string) (CreatorSearchResponse, error) {
	return CreatorSearchResponse{
		Query: query,
		Candidates: []CreatorSearchCandidate{
			{Platform: "apple", Kind: "rss", Name: query + " 播客", FeedURL: "https://example.com/podcast.xml", Match: "contains"},
			{Platform: "bestblogs", Kind: "wechat", Name: query + " 精选", FeedURL: "weread://mp/demo", Match: "contains"},
		},
		Platforms: []CreatorSearchPlatformStatus{
			{Platform: "apple", Label: "Apple 播客", Status: "ok", Count: 1},
			{Platform: "bestblogs", Label: "BestBlogs", Status: "ok", Count: 1},
		},
	}, nil
}

func (m *MockClient) CreateSources(ctx context.Context, inputs []SourceInput) (SourceBatchCreateResponse, error) {
	var res SourceBatchCreateResponse
	for _, in := range inputs {
		src, err := m.CreateSource(ctx, in)
		if err == nil {
			res.Created = append(res.Created, src)
		}
	}
	return res, nil
}

func (m *MockClient) BatchUpdateSources(_ context.Context, ids []int64, folderID *int64, enabled *bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	idSet := map[int64]bool{}
	for _, id := range ids {
		idSet[id] = true
	}
	for i := range m.sources {
		if idSet[m.sources[i].ID] {
			if folderID != nil {
				if *folderID == 0 {
					m.sources[i].FolderID = nil
				} else {
					fid := *folderID
					m.sources[i].FolderID = &fid
				}
			}
			if enabled != nil {
				m.sources[i].Enabled = *enabled
			}
		}
	}
	return nil
}

func (m *MockClient) BatchDeleteSources(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		_ = m.DeleteSource(ctx, id)
	}
	return nil
}

func (m *MockClient) FetchSourceIcon(context.Context, int64) ([]byte, error) {
	return nil, &Error{Status: 404, Code: "not_found", Message: "no icon"}
}

func (m *MockClient) folderSubtreeLocked(rootID int64) map[int64]bool {
	set := map[int64]bool{rootID: true}
	changed := true
	for changed {
		changed = false
		for _, f := range m.folders {
			if f.ParentID != nil && set[*f.ParentID] && !set[f.ID] {
				set[f.ID] = true
				changed = true
			}
		}
	}
	return set
}

func (m *MockClient) GetItems(_ context.Context, q ItemQuery) (ItemPage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var folderSet map[int64]bool
	if q.FolderID > 0 {
		folderSet = m.folderSubtreeLocked(q.FolderID)
	}
	sourceFolder := map[int64]*int64{}
	for _, s := range m.sources {
		sourceFolder[s.ID] = s.FolderID
	}
	needle := strings.ToLower(strings.TrimSpace(q.Q))
	var out []ItemSummary
	for _, it := range m.items {
		if q.SourceID > 0 && it.SourceID != q.SourceID {
			continue
		}
		if folderSet != nil {
			fid := sourceFolder[it.SourceID]
			if fid == nil || !folderSet[*fid] {
				continue
			}
		}
		if q.Unread && it.ReadAt != nil {
			continue
		}
		if q.Read && it.ReadAt == nil {
			continue
		}
		if q.Starred && it.StarredAt == nil {
			continue
		}
		if q.Later && it.LaterAt == nil {
			continue
		}
		if q.Notes && len(it.Notes) == 0 {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(it.Title+" "+it.Excerpt+" "+it.Source.Name), needle) {
			continue
		}
		out = append(out, it.ItemSummary)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return ItemPage{Items: out}, nil
}

func (m *MockClient) GetReaderStats(context.Context) (ReaderStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var st ReaderStats
	st.Total = len(m.items)
	for _, it := range m.items {
		if it.ReadAt == nil {
			st.Unread++
		} else {
			st.Read++
		}
		if it.StarredAt != nil {
			st.Starred++
		}
		if it.LaterAt != nil {
			st.Later++
		}
		if len(it.Notes) > 0 {
			st.Notes++
		}
	}
	return st, nil
}

func (m *MockClient) GetItem(_ context.Context, id int64) (ItemDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, it := range m.items {
		if it.ID == id {
			return it, nil
		}
	}
	return ItemDetail{}, &Error{Status: 404, Code: "not_found", Message: "文章不存在"}
}

func (m *MockClient) GetItemMarkdown(ctx context.Context, id int64) (string, error) {
	it, err := m.GetItem(ctx, id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("# %s\n\n来源：%s\n\n%s\n", it.Title, it.Source.Name, it.ContentText), nil
}

func (m *MockClient) FetchItemFullText(ctx context.Context, id int64) (ItemDetail, error) {
	return m.GetItem(ctx, id)
}

func (m *MockClient) PatchItemState(_ context.Context, id int64, patch ItemStatePatch) (ItemSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	for i := range m.items {
		if m.items[i].ID == id {
			if patch.Read != nil {
				if *patch.Read {
					m.items[i].ReadAt = &nowStr
				} else {
					m.items[i].ReadAt = nil
				}
			}
			if patch.Starred != nil {
				if *patch.Starred {
					m.items[i].StarredAt = &nowStr
				} else {
					m.items[i].StarredAt = nil
				}
			}
			if patch.Later != nil {
				if *patch.Later {
					m.items[i].LaterAt = &nowStr
				} else {
					m.items[i].LaterAt = nil
				}
			}
			m.recomputeUnreadLocked()
			return m.items[i].ItemSummary, nil
		}
	}
	return ItemSummary{}, &Error{Status: 404, Code: "not_found", Message: "文章不存在"}
}

func (m *MockClient) BatchItemState(ctx context.Context, ids []int64, patch ItemStatePatch) (BatchStateResponse, error) {
	var updated []int64
	for _, id := range ids {
		if _, err := m.PatchItemState(ctx, id, patch); err == nil {
			updated = append(updated, id)
		}
	}
	return BatchStateResponse{Updated: len(updated), IDs: updated}, nil
}

func (m *MockClient) MarkAllRead(_ context.Context, target MarkAllReadTarget) (BatchStateResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	var folderSet map[int64]bool
	if target.FolderID > 0 {
		folderSet = m.folderSubtreeLocked(target.FolderID)
	}
	sourceFolder := map[int64]*int64{}
	for _, s := range m.sources {
		sourceFolder[s.ID] = s.FolderID
	}
	var ids []int64
	for i := range m.items {
		if m.items[i].ReadAt != nil {
			continue
		}
		if target.SourceID > 0 && m.items[i].SourceID != target.SourceID {
			continue
		}
		if folderSet != nil {
			fid := sourceFolder[m.items[i].SourceID]
			if fid == nil || !folderSet[*fid] {
				continue
			}
		}
		m.items[i].ReadAt = &nowStr
		ids = append(ids, m.items[i].ID)
	}
	m.recomputeUnreadLocked()
	return BatchStateResponse{Updated: len(ids), IDs: ids}, nil
}

func (m *MockClient) SetItemEmailImages(_ context.Context, id int64, allowed bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == id {
			m.items[i].EmailImagesAllowed = allowed
			return nil
		}
	}
	return nil
}

func (m *MockClient) CreateItemNote(_ context.Context, id int64, input ItemNoteInput) (ItemNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	nowStr := time.Now().UTC().Format(time.RFC3339)
	color := input.Color
	if color == "" {
		color = "blue"
	}
	note := ItemNote{ID: m.nextID, ItemID: id, Quote: input.Quote, Note: input.Note, Color: color, CreatedAt: nowStr, UpdatedAt: nowStr}
	for i := range m.items {
		if m.items[i].ID == id {
			m.items[i].Notes = append(m.items[i].Notes, note)
			return note, nil
		}
	}
	return ItemNote{}, &Error{Status: 404, Code: "not_found", Message: "文章不存在"}
}

func (m *MockClient) DeleteItemNote(_ context.Context, id int64, noteID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == id {
			filtered := m.items[i].Notes[:0]
			for _, n := range m.items[i].Notes {
				if n.ID != noteID {
					filtered = append(filtered, n)
				}
			}
			m.items[i].Notes = filtered
			return nil
		}
	}
	return nil
}

func (m *MockClient) SavePodcastProgress(_ context.Context, id int64, posSec, durSec float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == id {
			m.items[i].PodcastPositionSeconds = posSec
			m.items[i].PodcastDurationSeconds = durSec
		}
	}
	return nil
}

func (m *MockClient) StreamSummary(_ context.Context, itemID int64, onEvent func(SummaryStreamEvent)) error {
	summary := AISummary{
		Model:       "demo-llm",
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Style:       "bullets",
		Points: []string{
			"核心观点 1：原生桌面端结合 WebView 可兼顾操作跟手度与复杂正文排版",
			"核心观点 2：通过 OIDC Cookie 同步保持多端订阅状态与媒体代理一致",
		},
	}
	m.mu.Lock()
	for i := range m.items {
		if m.items[i].ID == itemID {
			m.items[i].Summary = &summary
		}
	}
	m.mu.Unlock()
	if onEvent != nil {
		onEvent(SummaryStreamEvent{Type: "delta", Text: "- " + summary.Points[0] + "\n"})
		onEvent(SummaryStreamEvent{Type: "delta", Text: "- " + summary.Points[1]})
		onEvent(SummaryStreamEvent{Type: "done", Summary: &summary})
	}
	return nil
}

func (m *MockClient) StreamTranslation(_ context.Context, itemID int64, _ bool, onEvent func(TranslationStreamEvent)) error {
	m.mu.Lock()
	var detail ItemDetail
	found := false
	for _, it := range m.items {
		if it.ID == itemID {
			detail = it
			found = true
			break
		}
	}
	m.mu.Unlock()
	if !found {
		return &Error{Status: 404, Code: "not_found", Message: "文章不存在"}
	}
	tr := Translation{
		Title:        "[译] " + detail.Title,
		TargetLang:   "zh-CN",
		OriginalLang: "en",
		Model:        "demo-translator",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		ContentHTML:  "<p>【演示翻译】克制的边界、清晰的视觉层级与键盘优先的导航方式，共同构成了沉静的桌面工具体验。</p>",
	}
	m.mu.Lock()
	for i := range m.items {
		if m.items[i].ID == itemID {
			m.items[i].Translation = &tr
		}
	}
	m.mu.Unlock()
	if onEvent != nil {
		onEvent(TranslationStreamEvent{Type: "title", Title: tr.Title})
		onEvent(TranslationStreamEvent{Type: "segment", Index: 0, Text: "【演示翻译】克制的边界、清晰的视觉层级与键盘优先的导航方式。"})
		onEvent(TranslationStreamEvent{Type: "done", Translation: &tr})
	}
	return nil
}

func (m *MockClient) GetSettings(context.Context) (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings, nil
}

func (m *MockClient) PatchSettings(_ context.Context, patch map[string]any) (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := patch["reader"].(map[string]any); ok {
		if v, ok := r["theme"].(string); ok && v != "" {
			m.settings.Reader.Theme = v
		}
		if v, ok := r["accent"].(string); ok && v != "" {
			m.settings.Reader.Accent = v
		}
		if v, ok := r["font_size"].(int); ok && v > 0 {
			m.settings.Reader.FontSize = v
		}
		if v, ok := r["line_width"].(int); ok && v > 0 {
			m.settings.Reader.LineWidth = v
		}
		if v, ok := r["line_height"].(float64); ok && v > 0 {
			m.settings.Reader.LineHeight = v
		}
		if v, ok := r["auto_read"].(bool); ok {
			m.settings.Reader.AutoRead = v
		}
		if v, ok := r["remember_position"].(bool); ok {
			m.settings.Reader.RememberPosition = v
		}
		if v, ok := r["pinned_sources"].([]int64); ok {
			m.settings.Reader.PinnedSources = append([]int64(nil), v...)
		}
		if v, ok := r["views"].([]SavedView); ok {
			m.settings.Reader.Views = append([]SavedView(nil), v...)
		}
	}
	if a, ok := patch["ai"].(map[string]any); ok {
		if v, ok := a["enabled"].(bool); ok {
			m.settings.AI.Enabled = v
		}
		if v, ok := a["base_url"].(string); ok {
			m.settings.AI.BaseURL = v
		}
		if v, ok := a["model"].(string); ok {
			m.settings.AI.Model = v
		}
		if v, ok := a["summary_style"].(string); ok {
			m.settings.AI.SummaryStyle = v
		}
		if v, ok := a["target_lang"].(string); ok {
			m.settings.AI.TargetLang = v
		}
		if p, ok := a["prompts"].(map[string]any); ok {
			if v, ok := p["summary_bullets"].(string); ok {
				m.settings.AI.Prompts.SummaryBullets = v
			}
			if v, ok := p["summary_one"].(string); ok {
				m.settings.AI.Prompts.SummaryOne = v
			}
			if v, ok := p["digest_batch"].(string); ok {
				m.settings.AI.Prompts.DigestBatch = v
			}
			if v, ok := p["digest_merge"].(string); ok {
				m.settings.AI.Prompts.DigestMerge = v
			}
		}
	}
	if wPatch, ok := patch["wechat"].(map[string]any); ok {
		if v, ok := wPatch["enabled"].(bool); ok {
			m.settings.Wechat.Enabled = v
		}
	}
	if bPatch, ok := patch["backup"].(map[string]any); ok {
		if v, ok := bPatch["daily"].(bool); ok {
			m.settings.Backup.Daily = v
		}
		if v, ok := bPatch["keep"].(int); ok && v > 0 {
			m.settings.Backup.Keep = v
		}
		if v, ok := bPatch["keep"].(float64); ok && v > 0 {
			m.settings.Backup.Keep = int(v)
		}
	}
	if mcpPatch, ok := patch["mcp"].(map[string]any); ok {
		if v, ok := mcpPatch["enabled"].(bool); ok {
			m.settings.MCP.Enabled = v
		}
	}
	if emailPatch, ok := patch["email"].(map[string]any); ok {
		if v, ok := emailPatch["enabled"].(bool); ok {
			m.settings.Email.Enabled = v
		}
		if v, ok := emailPatch["block_remote_images"].(bool); ok {
			m.settings.Email.BlockRemoteImages = v
		}
		if v, ok := emailPatch["trusted_senders"].([]string); ok {
			m.settings.Email.TrustedSenders = append([]string(nil), v...)
		}
		if accs, ok := emailPatch["accounts"].([]EmailAccount); ok {
			prevPass := map[string]bool{}
			for _, cur := range m.settings.Email.Accounts {
				prevPass[cur.ID] = cur.PasswordSet
			}
			out := make([]EmailAccount, 0, len(accs))
			for _, acc := range accs {
				acc.PasswordSet = prevPass[acc.ID]
				out = append(out, acc)
			}
			m.settings.Email.Accounts = out
		}
		if accID, ok := emailPatch["account_id"].(string); ok && accID != "" {
			if pwd, hasPwd := emailPatch["password"]; hasPwd {
				for i := range m.settings.Email.Accounts {
					if m.settings.Email.Accounts[i].ID == accID {
						s, isStr := pwd.(string)
						m.settings.Email.Accounts[i].PasswordSet = isStr && strings.TrimSpace(s) != ""
					}
				}
			}
		}
	}
	return m.settings, nil
}

func (m *MockClient) TestAI(context.Context) (AITestResponse, error) {
	return AITestResponse{OK: true, LatencyMs: 120}, nil
}

func (m *MockClient) TestEmail(context.Context, EmailTestInput) (EmailTestResponse, error) {
	return EmailTestResponse{OK: true, Mailboxes: []string{"INBOX", "Newsletters"}}, nil
}

func (m *MockClient) RevealGlobalFeedToken(context.Context) (string, error) {
	return "rill_demo_feed_token_9f2a3f9a", nil
}

func (m *MockClient) ResetGlobalFeedToken(context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings.Feed.TokenMasked = "rill_••••••••7d12"
	return m.settings.Feed.TokenMasked, nil
}

func (m *MockClient) BackupNow(context.Context) (BackupSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	m.settings.Backup.LastBackupAt = &nowStr
	return m.settings.Backup, nil
}

func (m *MockClient) DownloadBackup(context.Context) ([]byte, string, error) {
	return []byte("SQLite format 3\x00demo-backup"), "rill-demo-backup.db", nil
}

func (m *MockClient) RestoreBackup(_ context.Context, _ string, data []byte) error {
	if len(data) == 0 {
		return &Error{Status: 400, Code: "invalid_backup", Message: "备份文件为空"}
	}
	return nil
}

func (m *MockClient) ScanWeRead(context.Context) (WechatQRCode, error) {
	m.mu.Lock()
	m.wereadPolls = 0
	m.mu.Unlock()
	return WechatQRCode{QRCode: demoQRCodeDataURI()}, nil
}

func (m *MockClient) WeReadScanStatus(context.Context) (WeReadScanStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wereadPolls++
	switch {
	case m.wereadPolls == 1:
		return WeReadScanStatus{State: "waiting", Message: "等待微信扫码"}, nil
	case m.wereadPolls == 2:
		return WeReadScanStatus{State: "waiting", Message: "已扫码，请在手机上确认"}, nil
	default:
		m.settings.Wechat.WeReadConnected = true
		m.settings.Wechat.WeReadCanRenew = true
		return WeReadScanStatus{State: "done", Message: "微信读书已连接"}, nil
	}
}

func demoQRCodeDataURI() string {
	const cells = 21
	const scale = 8
	const pad = 16
	size := cells*scale + pad*2
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	white := color.RGBA{255, 255, 255, 255}
	dark := color.RGBA{24, 24, 27, 255}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, white)
		}
	}
	isFinder := func(r, c int) (bool, bool) {
		if r < 0 || c < 0 || r > 6 || c > 6 {
			return false, false
		}
		border := r == 0 || c == 0 || r == 6 || c == 6
		core := r >= 2 && r <= 4 && c >= 2 && c <= 4
		return true, border || core
	}
	for r := 0; r < cells; r++ {
		for c := 0; c < cells; c++ {
			on := false
			if hit, val := isFinder(r, c); hit {
				on = val
			} else if hit, val := isFinder(r, c-14); hit {
				on = val
			} else if hit, val := isFinder(r-14, c); hit {
				on = val
			} else {
				on = (r*31+c*17+r*c*7)%11 < 5
			}
			if !on {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA(pad+c*scale+dx, pad+r*scale+dy, dark)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func (m *MockClient) WechatResolveArticle(_ context.Context, rawURL string) (WechatAccount, error) {
	return WechatAccount{FakeID: "demo_mp", Name: "公众号示例（" + rawURL + "）"}, nil
}
func (m *MockClient) CreateWechatSource(ctx context.Context, account, name, _ string, folderID *int64, opts ...CreateWechatOptions) (Source, error) {
	input := SourceInput{Kind: "wechat", Name: name, FeedURL: "weread://mp/" + account, FolderID: folderID}
	if len(opts) > 0 {
		input.RefreshSeconds = opts[0].RefreshSeconds
		input.RetentionDays = opts[0].RetentionDays
		input.RetentionMaxItems = opts[0].RetentionMaxItems
	}
	return m.CreateSource(ctx, input)
}
func (m *MockClient) GetChannels(context.Context) ([]PushChannel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]PushChannel(nil), m.channels...), nil
}
func (m *MockClient) CreateChannel(_ context.Context, input PushChannelInput) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	nowStr := time.Now().UTC().Format(time.RFC3339)
	ch := PushChannel{
		ID:        m.nextID,
		Name:      input.Name,
		Kind:      input.Kind,
		URLMasked: maskPreviewURL(input.URL),
		HasSecret: input.Secret != nil && strings.TrimSpace(*input.Secret) != "",
		Enabled:   input.Enabled,
		CreatedAt: nowStr,
		UpdatedAt: nowStr,
	}
	m.channels = append(m.channels, ch)
	return ch.ID, nil
}
func (m *MockClient) UpdateChannel(_ context.Context, id int64, input PushChannelInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.channels {
		if m.channels[i].ID == id {
			m.channels[i].Name = input.Name
			m.channels[i].Kind = input.Kind
			if strings.TrimSpace(input.URL) != "" {
				m.channels[i].URLMasked = maskPreviewURL(input.URL)
			}
			if input.Secret != nil {
				m.channels[i].HasSecret = strings.TrimSpace(*input.Secret) != ""
			}
			m.channels[i].Enabled = input.Enabled
			m.channels[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		}
	}
	return nil
}
func (m *MockClient) DeleteChannel(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.channels[:0]
	for _, ch := range m.channels {
		if ch.ID != id {
			out = append(out, ch)
		}
	}
	m.channels = out
	return nil
}
func (m *MockClient) TestChannel(context.Context, int64) error {
	return nil
}
func (m *MockClient) GetDigestRules(context.Context) ([]DigestRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]DigestRule(nil), m.digestRules...), nil
}
func (m *MockClient) CreateDigestRule(_ context.Context, input DigestRuleInput) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	rule := DigestRule{
		ID:            m.nextID,
		Name:          input.Name,
		Scope:         input.Scope,
		Period:        input.Period,
		RunAtLocal:    input.RunAtLocal,
		OnlyUnread:    input.OnlyUnread != nil && *input.OnlyUnread,
		PushWhenEmpty: input.PushWhenEmpty != nil && *input.PushWhenEmpty,
		Enabled:       input.Enabled == nil || *input.Enabled,
		ChannelIDs:    append([]int64(nil), input.ChannelIDs...),
	}
	if input.Weekday != nil {
		rule.Weekday = *input.Weekday
	}
	m.digestRules = append(m.digestRules, rule)
	return rule.ID, nil
}
func (m *MockClient) UpdateDigestRule(_ context.Context, id int64, input DigestRuleInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.digestRules {
		if m.digestRules[i].ID == id {
			if input.Name != "" {
				m.digestRules[i].Name = input.Name
			}
			if input.Period != "" {
				m.digestRules[i].Period = input.Period
			}
			if input.RunAtLocal != "" {
				m.digestRules[i].RunAtLocal = input.RunAtLocal
			}
			if input.Weekday != nil {
				m.digestRules[i].Weekday = *input.Weekday
			}
			if input.OnlyUnread != nil {
				m.digestRules[i].OnlyUnread = *input.OnlyUnread
			}
			if input.PushWhenEmpty != nil {
				m.digestRules[i].PushWhenEmpty = *input.PushWhenEmpty
			}
			if input.Enabled != nil {
				m.digestRules[i].Enabled = *input.Enabled
			}
			if input.Scope != nil {
				m.digestRules[i].Scope = input.Scope
			}
			if input.ChannelIDs != nil {
				m.digestRules[i].ChannelIDs = append([]int64(nil), input.ChannelIDs...)
			}
		}
	}
	return nil
}
func (m *MockClient) DeleteDigestRule(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.digestRules[:0]
	for _, r := range m.digestRules {
		if r.ID != id {
			out = append(out, r)
		}
	}
	m.digestRules = out
	return nil
}
func (m *MockClient) GetDigestReports(context.Context, int) ([]DigestReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]DigestReport(nil), m.digestReport...), nil
}
func (m *MockClient) RunDigestRule(_ context.Context, id int64) (DigestReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	name := "每日晨报"
	for _, r := range m.digestRules {
		if r.ID == id {
			name = r.Name
			break
		}
	}
	rep := DigestReport{
		ID:         m.nextID,
		RuleID:     id,
		RuleName:   name,
		ItemCount:  4,
		Status:     "ok",
		PushStatus: "ok",
		ContentMD:  "# " + name + "\n\n- 本期聚合 4 篇精选文章。",
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	m.digestReport = append([]DigestReport{rep}, m.digestReport...)
	return rep, nil
}
func (m *MockClient) PushDigestReport(_ context.Context, id int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.digestReport {
		if m.digestReport[i].ID == id {
			m.digestReport[i].PushStatus = "ok"
		}
	}
	return "ok", nil
}
func (m *MockClient) GetFilterRules(context.Context) ([]FilterRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]FilterRule(nil), m.filterRules...), nil
}
func (m *MockClient) CreateFilterRule(_ context.Context, input FilterRuleInput) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	rule := FilterRule{
		ID:         m.nextID,
		Name:       input.Name,
		Pattern:    input.Pattern,
		IsRegex:    input.IsRegex,
		MatchField: input.MatchField,
		Action:     input.Action,
		Scope:      input.Scope,
		Enabled:    input.Enabled == nil || *input.Enabled,
	}
	m.filterRules = append(m.filterRules, rule)
	return rule.ID, nil
}
func (m *MockClient) UpdateFilterRule(_ context.Context, id int64, input FilterRuleInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.filterRules {
		if m.filterRules[i].ID == id {
			if input.Name != "" {
				m.filterRules[i].Name = input.Name
			}
			if input.Pattern != "" {
				m.filterRules[i].Pattern = input.Pattern
			}
			m.filterRules[i].IsRegex = input.IsRegex
			if input.MatchField != "" {
				m.filterRules[i].MatchField = input.MatchField
			}
			if input.Action != "" {
				m.filterRules[i].Action = input.Action
			}
			if input.Scope != nil {
				m.filterRules[i].Scope = input.Scope
			}
			if input.Enabled != nil {
				m.filterRules[i].Enabled = *input.Enabled
			}
		}
	}
	return nil
}
func (m *MockClient) DeleteFilterRule(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.filterRules[:0]
	for _, r := range m.filterRules {
		if r.ID != id {
			out = append(out, r)
		}
	}
	m.filterRules = out
	return nil
}
func (m *MockClient) ApplyFilterRule(_ context.Context, id int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.filterRules {
		if m.filterRules[i].ID == id {
			m.filterRules[i].HitCount++
			return 1, nil
		}
	}
	return 0, nil
}

func maskPreviewURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) <= 24 {
		return raw
	}
	return raw[:20] + "••••"
}
func (m *MockClient) GetMCPTokens(context.Context) ([]MCPToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MCPToken(nil), m.mcpTokens...), nil
}
func (m *MockClient) CreateMCPToken(_ context.Context, name string) (MCPTokenCreated, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	tok := MCPToken{ID: m.nextID, Name: name, Masked: "mcp_••••demo", Enabled: true, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	m.mcpTokens = append(m.mcpTokens, tok)
	return MCPTokenCreated{MCPToken: tok, Token: "rill_mcp_demo_token_once"}, nil
}
func (m *MockClient) UpdateMCPToken(_ context.Context, id int64, patch map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.mcpTokens {
		if m.mcpTokens[i].ID == id {
			if v, ok := patch["enabled"].(bool); ok {
				m.mcpTokens[i].Enabled = v
			}
			if v, ok := patch["name"].(string); ok {
				m.mcpTokens[i].Name = v
			}
		}
	}
	return nil
}
func (m *MockClient) DeleteMCPToken(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.mcpTokens[:0]
	for _, tok := range m.mcpTokens {
		if tok.ID != id {
			out = append(out, tok)
		}
	}
	m.mcpTokens = out
	return nil
}
