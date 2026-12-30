package server

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sync/singleflight"

	"rill/internal/config"
	"rill/internal/database"
	"rill/internal/fetch"
	"rill/internal/secure"
)

type Options struct {
	DisableAuth         bool
	DisableScheduler    bool
	Now                 func() time.Time
	Logger              *slog.Logger
	Fetcher             *fetch.Client
	StaticDir           string
	DisableInitialFetch bool
	DisableBackfill     bool
	XAPIBase            string // 测试可覆盖 api.fxtwitter.com
	BskyAppViewBase     string // 测试可覆盖 public.api.bsky.app
	AppleAPIBase        string // 测试可覆盖 itunes.apple.com
	ApplePageBase       string // 测试可覆盖 podcasts.apple.com
	XiaoyuzhouBase      string // 测试可覆盖 www.xiaoyuzhoufm.com
	WeiboBase           string // 测试可覆盖 m.weibo.cn（REQ-054 微博渠道恢复）
	WeiboVisitorBase    string // 测试可覆盖 visitor.passport.weibo.cn
}

type App struct {
	cfg                          config.Config
	db                           *sql.DB
	logger                       *slog.Logger
	secret                       *secure.SecretBox
	fetcher                      *fetch.Client
	static                       string
	nowFn                        func() time.Time
	digestLocation               *time.Location
	disableAuth                  bool
	disableInitialFetch          bool
	disableBackfill              bool
	xAPIBase                     string
	xFeedBase                    string
	xFetchRetryDelay             time.Duration
	xFetchRetryCount             int
	bskyAppViewBase              string
	appleAPIBase                 string
	applePageBase                string
	xiaoyuzhouBase               string
	weiboBase                    string
	weiboVisitorBase             string
	weiboVisitorMu               sync.Mutex
	weiboVisitorCookieValue      string
	weiboVisitorExpires          time.Time
	weiboVisitorCooldown         time.Time
	bestblogsCatalogURL          string
	bestblogsCatalogBase         string
	bestblogsCatalogFallbackBase string
	bestblogsMu                  sync.Mutex
	bestblogsSources             []bestBlogsSource
	bestblogsFetchedAt           time.Time
	bestblogsGroup               singleflight.Group
	creatorSearchMu              sync.Mutex
	creatorSearchCache           map[string]creatorSearchCacheEntry

	fetchLocks sync.Map
	backupMu   sync.Mutex

	// 降级候选限流冷却：某个候选返回 429 后，一段时间内全站跳过它，
	// 避免「全部重试」的并发 + 反复点击把同一个公共实例（ruf.st）打死。
	fallbackChainMu        sync.Mutex
	fallbackChainCooldowns map[string]time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mediaGroup singleflight.Group
	iconGroup  singleflight.Group

	schedMu            sync.RWMutex
	schedLastTick      time.Time
	schedLastRetention time.Time

	wereadLoginMu      sync.Mutex
	wereadLogin        *wereadLoginSession
	wereadCooldownLock sync.Mutex
	wereadCooldownAt   time.Time
	// 微信读书主动续期（keep-alive）：wr_rt 长时间不使用会被服务端作废
	//（实测返回 -2013 鉴权失败 + 清空 Cookie），必须像官方网页一样定期换票。
	wereadKeepAliveMu   sync.Mutex
	wereadLastKeepAlive time.Time

	backfillRunning sync.Map

	mcpOnce sync.Once
	mcpHTTP http.Handler

	// REQ-052：按 scopes 签名缓存的 MCP server 实例（tools/list 过滤）。
	mcpMu      sync.Mutex
	mcpServers map[string]*mcp.Server
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	return NewWithOptions(ctx, cfg, Options{})
}

func NewWithOptions(ctx context.Context, cfg config.Config, opts Options) (*App, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.CacheDir, 0o750); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(cfg.DataDir, "rill.db")
	db, err := database.Open(ctx, dbPath)
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(ctx, db, dbPath, filepath.Join(cfg.DataDir, "backups")); err != nil {
		_ = db.Close()
		return nil, err
	}
	secret, err := secure.LoadOrCreateKey(cfg.DataDir)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	fetcher := opts.Fetcher
	if fetcher == nil {
		fetcher = fetch.NewClient(cfg.OutboundUserAgent)
	}
	appleAPIBase := strings.TrimRight(strings.TrimSpace(opts.AppleAPIBase), "/")
	if appleAPIBase == "" {
		appleAPIBase = "https://itunes.apple.com"
	}
	applePageBase := strings.TrimRight(strings.TrimSpace(opts.ApplePageBase), "/")
	if applePageBase == "" {
		applePageBase = "https://podcasts.apple.com"
	}
	xiaoyuzhouBase := strings.TrimRight(strings.TrimSpace(opts.XiaoyuzhouBase), "/")
	if xiaoyuzhouBase == "" {
		xiaoyuzhouBase = "https://www.xiaoyuzhoufm.com"
	}
	weiboBase := strings.TrimRight(strings.TrimSpace(opts.WeiboBase), "/")
	if weiboBase == "" {
		weiboBase = "https://m.weibo.cn"
	}
	weiboVisitorBase := strings.TrimRight(strings.TrimSpace(opts.WeiboVisitorBase), "/")
	if weiboVisitorBase == "" {
		weiboVisitorBase = "https://visitor.passport.weibo.cn"
	}
	// X API/feed base: tests override via Options; deployments override via
	// RILL_X_API_BASE / RILL_X_FEED_BASE (LPK points them at the sidecar).
	xAPIBase := strings.TrimRight(strings.TrimSpace(opts.XAPIBase), "/")
	if xAPIBase == "" {
		xAPIBase = strings.TrimRight(strings.TrimSpace(cfg.XAPIBase), "/")
	}
	xFeedBase := strings.TrimRight(strings.TrimSpace(cfg.XFeedBase), "/")
	appCtx, cancel := context.WithCancel(ctx)
	digestLocation := time.Local
	if name := strings.TrimSpace(cfg.Timezone); name != "" {
		if loc, locErr := time.LoadLocation(name); locErr == nil {
			digestLocation = loc
		} else {
			logger.Warn("digest timezone unavailable, falling back to system local", "timezone", name, "err", locErr)
		}
	}
	app := &App{
		cfg:                          cfg,
		db:                           db,
		logger:                       logger,
		secret:                       secret,
		fetcher:                      fetcher,
		nowFn:                        nowFn,
		digestLocation:               digestLocation,
		disableAuth:                  opts.DisableAuth,
		disableInitialFetch:          opts.DisableInitialFetch,
		disableBackfill:              opts.DisableBackfill,
		xAPIBase:                     xAPIBase,
		xFeedBase:                    xFeedBase,
		xFetchRetryDelay:             10 * time.Second,
		xFetchRetryCount:             2,
		bskyAppViewBase:              opts.BskyAppViewBase,
		appleAPIBase:                 appleAPIBase,
		applePageBase:                applePageBase,
		xiaoyuzhouBase:               xiaoyuzhouBase,
		weiboBase:                    weiboBase,
		weiboVisitorBase:             weiboVisitorBase,
		bestblogsCatalogURL:          strings.TrimSpace(cfg.BestBlogsCatalogURL),
		bestblogsCatalogBase:         bestBlogsCatalogBase,
		bestblogsCatalogFallbackBase: bestBlogsCatalogFallbackBase,
		ctx:                          appCtx,
		cancel:                       cancel,
	}
	if err := app.bootstrapSettings(ctx); err != nil {
		cancel()
		_ = db.Close()
		return nil, err
	}
	app.repairDigestNextRuns(appCtx)
	app.cleanupSessions(ctx)
	// BUG-006：旧版本创建的邮件聚合源名为「邮件收集箱」且未分组；启动时
	// 按当前邮箱文件夹补名/补组，不创建源、不覆盖用户手动改名/移动。
	app.normalizeEmailSources(ctx)
	// 注意：不在启动时清理 X 头像缓存（REQ-048）。旧逻辑每次重启删光 X 头像
	// 文件再惰性重取，撞上 unavatar 间歇失败会把头像弄丢；现在头像常驻本地、
	// 每次抓取成功后台强制刷新覆盖，失败保留旧图。
	app.static = resolveStaticDir(cfg.WebDir, opts.StaticDir)
	if !opts.DisableScheduler {
		app.wg.Add(1)
		go func() {
			defer app.wg.Done()
			app.runScheduler(appCtx)
		}()
	}
	return app, nil
}

func (a *App) now() time.Time { return a.nowFn().UTC() }

func (a *App) Close() {
	a.cancel()
	a.wg.Wait()
	if a.db != nil {
		_ = a.db.Close()
	}
}

func (a *App) Handler() http.Handler {
	return a.routes()
}

func logLevel(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func resolveStaticDir(explicit, option string) string {
	candidates := make([]string, 0, 4)
	if option != "" {
		candidates = append(candidates, option)
	}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	candidates = append(candidates, "web/dist", "../web/dist")
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		candidates = append(candidates, filepath.Join(dir, "web/dist"), filepath.Join(dir, "../web/dist"))
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		absolute, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		info, err := os.Stat(filepath.Join(absolute, "index.html"))
		if err == nil && !info.IsDir() {
			return absolute
		}
	}
	return ""
}
