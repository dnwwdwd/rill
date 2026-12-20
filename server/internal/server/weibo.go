package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rill/internal/fetch"
)

// 微博渠道（REQ-054 / DEC-038）：匿名访客态抓取，撤销 DEC-026 的移除决策。
// 链路：genvisitor2 访客 Cookie → m.weibo.cn/api/container/getIndex。
// 不保存用户微博 Cookie；不读取受限内容；不支持匿名翻页与历史回补。

const (
	// 访客 Cookie 内存缓存 TTL（实测可用约 1 小时）。
	weiboVisitorCookieTTL = time.Hour
	// 续期失败后的冷却窗口，避免高频打微博触发更严的风控。
	weiboVisitorRenewCooldown = 5 * time.Minute
	// 风控重试参数：最多 3 次尝试，退避 800ms / 1.6s，每次换新访客 Cookie。
	weiboRiskRetries    = 3
	weiboRiskBackoff    = 800 * time.Millisecond
	weiboRiskBackoffMax = 1600 * time.Millisecond

	weiboMobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1"

	weiboWeiboLayout = "Mon Jan 02 15:04:05 -0700 2006"
)

var (
	weiboUIDPattern     = regexp.MustCompile(`^\d{5,20}$`)
	weiboProfilePattern = regexp.MustCompile(`(?i)^(?:https?://)?(?:www\.|m\.)?(?:weibo\.com|weibo\.cn)/(?:u|profile)/(\d{5,20})(?:[/?#]|$)`)
	weiboNamePattern    = regexp.MustCompile(`(?i)^(?:https?://)?m\.weibo\.cn/n/([^/?#]+)`)
	weiboStatusPattern  = regexp.MustCompile(`(?i)^(?:https?://)?(?:www\.|m\.)?(?:weibo\.com|weibo\.cn)/(?:status(?:es)?/([A-Za-z0-9]+)|[^/?#]+/([A-Za-z0-9]+))(?:[/?#]|$)`)
)

// weiboRef 是从粘贴输入解析出的微博账号/帖子引用。
type weiboRef struct {
	UID    string
	Name   string
	PostID string
}

// weiboRefFromInput 解析 weibo:// 前缀与微博主页/昵称/帖子链接。
// t.cn 短链等无法本地解析的输入返回 ok=false，由 resolve 流程跟随重定向后再解析。
func weiboRefFromInput(raw string) (weiboRef, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return weiboRef{}, false
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "weibo://user/") {
		uid := strings.TrimSpace(value[len("weibo://user/"):])
		if weiboUIDPattern.MatchString(uid) {
			return weiboRef{UID: uid}, true
		}
		return weiboRef{}, false
	}
	if strings.HasPrefix(lower, "weibo:") {
		uid := strings.TrimSpace(value[len("weibo:"):])
		if weiboUIDPattern.MatchString(uid) {
			return weiboRef{UID: uid}, true
		}
		return weiboRef{}, false
	}
	if match := weiboProfilePattern.FindStringSubmatch(value); match != nil {
		return weiboRef{UID: match[1]}, true
	}
	if match := weiboNamePattern.FindStringSubmatch(value); match != nil {
		name, err := url.PathUnescape(match[1])
		if err != nil || name == "" {
			return weiboRef{}, false
		}
		return weiboRef{Name: name}, true
	}
	// 单条帖子：m.weibo.cn/status/{bid} 或 weibo.com/{uid或handle}/{bid}。
	if match := weiboStatusPattern.FindStringSubmatch(value); match != nil {
		bid := match[1]
		if bid == "" {
			bid = match[2]
		}
		// 只对 weibo.com/{handle}/{bid} 形态排除主页/昵称路径
		// （/u/、/profile/、/n/）；显式 /status(es)/ 直接接受。
		if bid == "" || match[1] == "" {
			firstSegment := ""
			if parsed, err := url.Parse(normalizeInputURL(value)); err == nil {
				segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
				if len(segments) > 0 {
					firstSegment = strings.ToLower(segments[0])
				}
			}
			switch firstSegment {
			case "u", "profile", "status", "statuses", "n":
				return weiboRef{}, false
			}
		}
		if bid != "" && !weiboUIDPattern.MatchString(bid) {
			return weiboRef{PostID: bid}, true
		}
	}
	return weiboRef{}, false
}

// weiboFeedURLFromUID 构造源 feed_url。
func weiboFeedURLFromUID(uid string) string {
	return "weibo://user/" + uid
}

// weiboUIDFromFeedURL 从 weibo://user/{uid} 取 UID；非 weibo 源返回 false。
func weiboUIDFromFeedURL(feedURL string) (string, bool) {
	if !strings.HasPrefix(feedURL, "weibo://user/") {
		return "", false
	}
	uid := strings.TrimSpace(strings.TrimPrefix(feedURL, "weibo://user/"))
	if !weiboUIDPattern.MatchString(uid) {
		return "", false
	}
	return uid, true
}

type weiboVisitorPayload struct {
	RetCode int `json:"retcode"`
	Data    struct {
		Sub  string `json:"sub"`
		Subp string `json:"subp"`
	} `json:"data"`
}

// weiboVisitorCookie 返回匿名访客 Cookie（"SUB=…; SUBP=…"）。renew=true 强制重取；
// 续期失败后进入冷却窗口，冷却期内直接报错，避免高频触发风控。
func (a *App) weiboVisitorCookie(ctx context.Context, renew bool) (string, error) {
	a.weiboVisitorMu.Lock()
	defer a.weiboVisitorMu.Unlock()
	now := a.now()
	if !renew {
		if a.weiboVisitorCookieValue != "" && now.Before(a.weiboVisitorExpires) {
			return a.weiboVisitorCookieValue, nil
		}
	} else if now.Before(a.weiboVisitorCooldown) {
		return "", fmt.Errorf("微博访客态续期冷却中，请稍后再试")
	}
	base := strings.TrimRight(a.weiboVisitorBase, "/")
	endpoint := base + "/visitor/genvisitor2"
	form := url.Values{}
	form.Set("cb", "gen_callback")
	form.Set("fp", strconv.FormatInt(now.UnixMilli(), 10))
	form.Set("request_id", strconv.FormatInt(now.Unix(), 10))
	form.Set("tid", "")
	form.Set("from", "weibo")
	form.Set("webdriver", "false")
	form.Set("rid", strconv.FormatInt(now.UnixMilli(), 10))
	form.Set("return_url", a.weiboBase+"/")
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("构造访客请求失败")
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", weiboMobileUA)
	request.Header.Set("Referer", a.weiboBase+"/")
	response, err := a.fetcher.HTTP.Do(request)
	if err != nil {
		if renew {
			a.weiboVisitorCooldown = now.Add(weiboVisitorRenewCooldown)
		}
		return "", fmt.Errorf("微博访客服务无法访问：%s", weiboSafeErrorText(err.Error()))
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		if renew {
			a.weiboVisitorCooldown = now.Add(weiboVisitorRenewCooldown)
		}
		return "", fmt.Errorf("微博访客响应读取失败")
	}
	cookie := weiboCookieFromResponse(response.Header)
	if cookie == "" {
		cookie = weiboCookieFromBody(body)
	}
	if cookie == "" {
		if renew {
			a.weiboVisitorCooldown = now.Add(weiboVisitorRenewCooldown)
		}
		return "", fmt.Errorf("微博没有下发访客态（HTTP %d）", response.StatusCode)
	}
	a.weiboVisitorCookieValue = cookie
	a.weiboVisitorExpires = now.Add(weiboVisitorCookieTTL)
	a.weiboVisitorCooldown = time.Time{}
	return cookie, nil
}

// weiboSafeErrorText 截断上游错误信息，避免把内部细节透出给用户。
func weiboSafeErrorText(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 240 {
		value = value[:240] + "…"
	}
	return value
}

// weiboCookieFromResponse 优先读取 genvisitor2 的 Set-Cookie（SUB/SUBP）。
func weiboCookieFromResponse(header http.Header) string {
	pieces := make([]string, 0, 2)
	for _, raw := range header.Values("Set-Cookie") {
		pair := strings.SplitN(raw, ";", 2)[0]
		name := strings.SplitN(pair, "=", 2)[0]
		if name == "SUB" || name == "SUBP" {
			pieces = append(pieces, pair)
		}
	}
	return strings.Join(pieces, "; ")
}

// weiboCookieFromBody 兜底从 JSONP 响应体解析 SUB/SUBP。
func weiboCookieFromBody(body []byte) string {
	start := strings.IndexByte(string(body), '(')
	end := strings.LastIndexByte(string(body), ')')
	if start < 0 || end <= start {
		return ""
	}
	var payload weiboVisitorPayload
	if err := json.Unmarshal([]byte(string(body)[start+1:end]), &payload); err != nil {
		return ""
	}
	if payload.Data.Sub == "" || payload.Data.Subp == "" {
		return ""
	}
	return "SUB=" + payload.Data.Sub + "; SUBP=" + payload.Data.Subp
}

type weiboUser struct {
	ID              int64  `json:"id"`
	ScreenName      string `json:"screen_name"`
	Description     string `json:"description"`
	ProfileImageURL string `json:"profile_image_url"`
	AvatarHD        string `json:"avatar_hd"`
}

type weiboPic struct {
	Large struct {
		URL string `json:"url"`
	} `json:"large"`
	URL string `json:"url"`
}

type weiboMBlog struct {
	ID             json.Number    `json:"id"`
	Bid            string         `json:"bid"`
	CreatedAt      string         `json:"created_at"`
	Text           string         `json:"text"`
	IsLongText     bool           `json:"isLongText"`
	Pics           []weiboPic     `json:"pics"`
	PageInfo       *weiboPageInfo `json:"page_info"`
	ScreenName     string         `json:"screen_name"`
	User           weiboUser      `json:"user"`
	RetweetedState *struct {
		ID         json.Number    `json:"id"`
		Bid        string         `json:"bid"`
		Text       string         `json:"text"`
		User       weiboUser      `json:"user"`
		IsLongText bool           `json:"isLongText"`
		PageInfo   *weiboPageInfo `json:"page_info"`
	} `json:"retweeted_status"`
}

// weiboPageInfo 是视频帖的媒体信息（REQ-058）：mp4 直链与封面帧。
// streaming_url 通常是最高画质 mp4；hd/sd 作兜底。
type weiboPageInfo struct {
	Type    string `json:"type"`
	PagePic struct {
		URL string `json:"url"`
	} `json:"page_pic"`
	MediaInfo struct {
		StreamingURL string `json:"streaming_url"`
		MP4HD        string `json:"mp4_hd_url"`
		MP4SD        string `json:"mp4_sd_url"`
	} `json:"media_info"`
}

// weiboVideoURL 返回可直接内联播放的 mp4 直链（streaming → hd → sd）。
func (p *weiboPageInfo) weiboVideoURL() string {
	if p == nil || p.Type != "video" {
		return ""
	}
	for _, candidate := range []string{p.MediaInfo.StreamingURL, p.MediaInfo.MP4HD, p.MediaInfo.MP4SD} {
		lower := strings.ToLower(strings.TrimSpace(candidate))
		if strings.HasPrefix(lower, "https://") && (strings.HasSuffix(lower, ".mp4") || strings.Contains(lower, ".mp4?")) {
			return strings.TrimSpace(candidate)
		}
	}
	return ""
}

// weiboVideoHTML 生成正文里的内联播放器（无可用直链时返回空串）。
func (p *weiboPageInfo) weiboVideoHTML() string {
	videoURL := p.weiboVideoURL()
	if videoURL == "" {
		return ""
	}
	tag := `<p><video src="` + escapeHTML(videoURL) + `" controls playsinline="1"`
	if poster := strings.TrimSpace(p.PagePic.URL); poster != "" {
		tag += ` poster="` + escapeHTML(poster) + `"`
	}
	return tag + "></video></p>"
}

type weiboContainerResponse struct {
	OK   int    `json:"ok"`
	Msg  string `json:"msg"`
	Data struct {
		UserInfo weiboUser `json:"userInfo"`
		Cards    []struct {
			MBlog *weiboMBlog `json:"mblog"`
		} `json:"cards"`
	} `json:"data"`
}

type weiboShowResponse struct {
	OK   int `json:"ok"`
	Data struct {
		ID        json.Number `json:"id"`
		Bid       string      `json:"bid"`
		Text      string      `json:"text"`
		CreatedAt string      `json:"created_at"`
		User      weiboUser   `json:"user"`
	} `json:"data"`
}

// weiboRiskError 标记需要换新访客 Cookie 重试的风控信号（432 / ok:-100）。
type weiboRiskError struct{ msg string }

func (e *weiboRiskError) Error() string { return e.msg }

func (a *App) weiboAPIRequest(ctx context.Context, endpoint string, referer string) ([]byte, error) {
	cookie, err := a.weiboVisitorCookie(ctx, false)
	if err != nil {
		return nil, err
	}
	headers := http.Header{}
	headers.Set("User-Agent", weiboMobileUA)
	headers.Set("Referer", referer)
	headers.Set("Cookie", cookie)
	headers.Set("Accept", "application/json, text/plain, */*")
	response, err := a.fetcher.GetBytes(ctx, endpoint, 5<<20, headers)
	if err != nil {
		var statusErr *fetch.HTTPStatusError
		if errors.As(err, &statusErr) && statusErr.Status == http.StatusLocked {
			return nil, &weiboRiskError{msg: "微博要求登录或访客态已失效（432）"}
		}
		return nil, err
	}
	// ok:-100 是微博的登录/风控信号（getIndex 与 /statuses/show 都会返回），
	// 与 432 一样触发换新访客 Cookie 重试。
	var okProbe struct {
		OK *int `json:"ok"`
	}
	if json.Unmarshal(response.Body, &okProbe) == nil && okProbe.OK != nil && *okProbe.OK == -100 {
		return nil, &weiboRiskError{msg: "微博要求登录或访客态已失效"}
	}
	return response.Body, nil
}

// weiboAPIRequestRenewing 对风控信号换新访客 Cookie 重试（REQ-054：最多 3 次
// 尝试、800ms/1.6s 退避）；其他错误原样返回。
func (a *App) weiboAPIRequestRenewing(ctx context.Context, endpoint, referer string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < weiboRiskRetries; attempt++ {
		if attempt > 0 {
			delay := weiboRiskBackoff << (attempt - 1)
			if delay > weiboRiskBackoffMax {
				delay = weiboRiskBackoffMax
			}
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			}
			if _, err := a.weiboVisitorCookie(ctx, true); err != nil {
				return nil, err
			}
		}
		body, err := a.weiboAPIRequest(ctx, endpoint, referer)
		if err == nil {
			return body, nil
		}
		var riskErr *weiboRiskError
		if !errors.As(err, &riskErr) {
			return nil, err
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("微博请求失败")
	}
	return nil, lastErr
}

// weiboFollowRedirects 跟随 t.cn 等短链重定向（fetcher 内置 ≤3 次），
// 返回最终 URL 供 weiboRefFromInput 再解析。
func (a *App) weiboFollowRedirects(ctx context.Context, rawURL string) (string, error) {
	headers := http.Header{}
	headers.Set("User-Agent", weiboMobileUA)
	response, err := a.fetcher.GetBytes(ctx, rawURL, 1<<20, headers)
	if err != nil {
		return "", fmt.Errorf("微博链接无法访问：%s", weiboSafeErrorText(err.Error()))
	}
	final := strings.TrimSpace(response.FinalURL)
	if final == "" {
		return "", fmt.Errorf("微博链接解析失败")
	}
	return final, nil
}

// weiboResolveUIDByNickname 用 m.weibo.cn/n/{name} 的 302 目标解析 UID。
func (a *App) weiboResolveUIDByNickname(ctx context.Context, name string) (string, error) {
	endpoint := a.weiboBase + "/n/" + url.PathEscape(name)
	headers := http.Header{}
	headers.Set("User-Agent", weiboMobileUA)
	cookie, err := a.weiboVisitorCookie(ctx, false)
	if err == nil {
		headers.Set("Cookie", cookie)
	}
	response, err := a.fetcher.GetBytes(ctx, endpoint, 1<<20, headers)
	if err != nil {
		return "", fmt.Errorf("微博昵称解析失败：%s", weiboSafeErrorText(err.Error()))
	}
	finalURL := strings.ToLower(response.FinalURL)
	if match := weiboProfilePattern.FindStringSubmatch(finalURL); match != nil {
		return match[1], nil
	}
	// 未重定向到 /u/{uid} 时尝试直接解析页面数据。
	if match := regexp.MustCompile(`/u/(\d{5,20})`).FindStringSubmatch(finalURL); match != nil {
		return match[1], nil
	}
	return "", fmt.Errorf("微博昵称「%s」不存在或无法解析", name)
}

// weiboResolveUIDByPost 经 /statuses/show?id={bid} 反查作者 UID。
func (a *App) weiboResolveUIDByPost(ctx context.Context, bid string) (string, error) {
	endpoint := a.weiboBase + "/statuses/show?id=" + url.QueryEscape(bid)
	body, err := a.weiboAPIRequestRenewing(ctx, endpoint, a.weiboBase+"/")
	if err != nil {
		return "", fmt.Errorf("微博帖子解析失败：%v", err)
	}
	var payload weiboShowResponse
	if err := json.Unmarshal(body, &payload); err != nil || payload.OK != 1 {
		return "", fmt.Errorf("微博帖子不存在或已删除")
	}
	uid := strings.TrimSpace(strconv.FormatInt(payload.Data.User.ID, 10))
	if uid == "" || uid == "0" {
		return "", fmt.Errorf("微博帖子没有返回作者信息")
	}
	return uid, nil
}

// weiboProfileMeta 取账号信息（昵称、头像），用于 resolve 候选与搜索。
func (a *App) weiboProfileMeta(ctx context.Context, uid string) (weiboUser, error) {
	endpoint := a.weiboBase + "/api/container/getIndex?type=uid&value=" + url.QueryEscape(uid)
	body, err := a.weiboAPIRequestRenewing(ctx, endpoint, a.weiboBase+"/u/"+uid)
	if err != nil {
		return weiboUser{}, err
	}
	var payload weiboContainerResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return weiboUser{}, fmt.Errorf("微博返回的数据无法解析")
	}
	user := payload.Data.UserInfo
	if user.ID == 0 || strings.TrimSpace(user.ScreenName) == "" {
		return weiboUser{}, fmt.Errorf("微博账号不存在或仅登录可见")
	}
	return user, nil
}

func weiboCandidateFromUser(user weiboUser, note string) ResolveCandidate {
	uid := strconv.FormatInt(user.ID, 10)
	icon := strings.TrimSpace(user.AvatarHD)
	if icon == "" {
		icon = strings.TrimSpace(user.ProfileImageURL)
	}
	// Partial 不标注（2026-12-14 用户决策）：链接解析出的账号是唯一确定的，
	// 前端对唯一且非 partial 的候选直接创建，不再弹确认列表；「最近约 10–100
	// 条（非全量）」的限制由 note 随源落库，源详情/诊断可见。创作者搜索候选
	// 仍显式标 partial（多候选选择 UI，无影响）。
	return ResolveCandidate{
		Platform: "weibo",
		Kind:     "rss",
		Name:     strings.TrimSpace(user.ScreenName),
		FeedURL:  weiboFeedURLFromUID(uid),
		SiteURL:  "https://weibo.com/" + uid + "/",
		IconURL:  icon,
		Note:     note,
	}
}

// resolveWeiboRef 把 weiboRef 解析为候选（UID 直接取资料；昵称先 302 解析；帖子反查作者）。
func (a *App) resolveWeiboRef(ctx context.Context, ref weiboRef) ([]ResolveCandidate, bool, error) {
	note := "微博时间线 · 最近约 10–100 条（匿名访客态，非全量，无历史回补）"
	switch {
	case ref.UID != "":
		user, err := a.weiboProfileMeta(ctx, ref.UID)
		if err != nil {
			return nil, true, err
		}
		return []ResolveCandidate{weiboCandidateFromUser(user, note)}, true, nil
	case ref.Name != "":
		uid, err := a.weiboResolveUIDByNickname(ctx, ref.Name)
		if err != nil {
			return nil, true, err
		}
		user, err := a.weiboProfileMeta(ctx, uid)
		if err != nil {
			return nil, true, err
		}
		return []ResolveCandidate{weiboCandidateFromUser(user, note)}, true, nil
	case ref.PostID != "":
		uid, err := a.weiboResolveUIDByPost(ctx, ref.PostID)
		if err != nil {
			return nil, true, err
		}
		user, err := a.weiboProfileMeta(ctx, uid)
		if err != nil {
			return nil, true, err
		}
		return []ResolveCandidate{weiboCandidateFromUser(user, note)}, true, nil
	}
	return nil, false, fmt.Errorf("无法识别微博链接或 UID")
}

// resolveWeiboProfile 取 UID 的候选（live 验证用）。
func (a *App) resolveWeiboProfile(ctx context.Context, uid string) ([]ResolveCandidate, error) {
	candidates, _, err := a.resolveWeiboRef(ctx, weiboRef{UID: uid})
	return candidates, err
}

// resolveWeiboBareUID 裸数字 UID 的解析；找不到账号时返回 notFound，
// resolve 流程据此回退 Apple Podcasts。
func (a *App) resolveWeiboBareUID(ctx context.Context, value string) ([]ResolveCandidate, bool, error) {
	if !weiboUIDPattern.MatchString(value) {
		return nil, false, nil
	}
	user, err := a.weiboProfileMeta(ctx, value)
	if err != nil {
		return nil, false, nil
	}
	note := "微博时间线 · 最近约 10–100 条（匿名访客态，非全量，无历史回补）"
	return []ResolveCandidate{weiboCandidateFromUser(user, note)}, true, nil
}

func (a *App) weiboBaseURL() *url.URL {
	base, _ := url.Parse(strings.TrimRight(a.weiboBase, "/") + "/")
	return base
}

func weiboParseCreatedAt(raw string) (time.Time, bool) {
	parsed, err := time.Parse(weiboWeiboLayout, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, false
	}
	return parsed.UTC(), true
}

// weiboLongText 拉取长文全文；失败时返回空串，调用方保留列表摘要。
func (a *App) weiboLongText(ctx context.Context, id string) string {
	endpoint := a.weiboBase + "/statuses/show?id=" + url.QueryEscape(id)
	body, err := a.weiboAPIRequestRenewing(ctx, endpoint, a.weiboBase+"/")
	if err != nil {
		return ""
	}
	var payload weiboShowResponse
	if err := json.Unmarshal(body, &payload); err != nil || payload.OK != 1 {
		return ""
	}
	return strings.TrimSpace(payload.Data.Text)
}

// fetchWeibo 抓取 weibo://user/{uid} 源的时间线并转为 FeedResult。
func (a *App) fetchWeibo(ctx context.Context, source dbSource) (*fetch.FeedResult, error) {
	uid, ok := weiboUIDFromFeedURL(source.FeedURL)
	if !ok {
		return nil, fmt.Errorf("微博源地址无效")
	}
	endpoint := a.weiboBase + "/api/container/getIndex?type=uid&value=" + url.QueryEscape(uid) +
		"&containerid=107603" + url.QueryEscape(uid) + "&count=100"
	body, err := a.weiboAPIRequestRenewing(ctx, endpoint, a.weiboBase+"/u/"+uid)
	if err != nil {
		return nil, err
	}
	var payload weiboContainerResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("微博返回的数据无法解析")
	}
	if payload.OK != 1 {
		if payload.OK == -100 {
			return nil, &weiboRiskError{msg: "微博要求登录或访客态已失效"}
		}
		message := strings.TrimSpace(payload.Msg)
		if message == "" {
			message = strconv.Itoa(payload.OK)
		}
		return nil, fmt.Errorf("微博时间线读取失败：%s", message)
	}
	author := strings.TrimSpace(payload.Data.UserInfo.ScreenName)
	if author == "" {
		author = source.Name
	}
	icon := strings.TrimSpace(payload.Data.UserInfo.AvatarHD)
	if icon == "" {
		icon = strings.TrimSpace(payload.Data.UserInfo.ProfileImageURL)
	}
	result := &fetch.FeedResult{
		Title:      author + "的微博",
		Link:       "https://weibo.com/" + uid + "/",
		IconURL:    icon,
		HTTPStatus: http.StatusOK,
	}
	base := a.weiboBaseURL()
	now := a.now()
	for _, card := range payload.Data.Cards {
		blog := card.MBlog
		if blog == nil {
			continue
		}
		item, itemErr := a.weiboFeedItem(ctx, author, blog, base, source.FeedToken)
		if itemErr != nil {
			continue
		}
		if item.PublishedAt.IsZero() {
			item.PublishedAt = now
			item.PublishedEstimated = true
		}
		item.ContentHash = feedItemHash(item)
		result.Items = append(result.Items, item)
	}
	if len(result.Items) == 0 {
		return nil, fmt.Errorf("微博时间线没有返回内容（可能仅登录可见）")
	}
	return result, nil
}

func (a *App) weiboFeedItem(ctx context.Context, author string, blog *weiboMBlog, base *url.URL, token string) (fetch.FeedItem, error) {
	mid := strings.TrimSpace(blog.ID.String())
	bid := strings.TrimSpace(blog.Bid)
	if mid == "" {
		return fetch.FeedItem{}, fmt.Errorf("微博条目缺少 id")
	}
	itemURL := "https://m.weibo.cn/status/" + url.PathEscape(bid)
	if bid == "" {
		itemURL = "https://m.weibo.cn/statuses/show?id=" + url.QueryEscape(mid)
	}
	text := strings.TrimSpace(blog.Text)
	// 长文：列表 text 是摘要，抓全文；失败保留摘要并继续。
	if blog.IsLongText {
		if full := a.weiboLongText(ctx, mid); full != "" {
			text = full
		}
	}
	// 视频帖等会在 text 里内嵌微博自带的装饰图标（url-icon span），例如
	// timeline_card_small_video_default.png——被当正文图片缓存后既出现在
	// 正文里还会成为列表封面（BUG-023）。剥掉图标 span；表情类图标用 alt
	// 文本替代，链接卡片保留 surl-text 文字。
	text = weiboStripInlineIcons(text)
	itemAuthor := author
	if name := strings.TrimSpace(blog.User.ScreenName); name != "" {
		itemAuthor = name
	}
	var rawHTML strings.Builder
	if retweet := blog.RetweetedState; retweet != nil {
		origin := strings.TrimSpace(retweet.User.ScreenName)
		retweetText := strings.TrimSpace(retweet.Text)
		if retweet.IsLongText {
			retweetID := strings.TrimSpace(retweet.ID.String())
			if retweetID != "" {
				if full := a.weiboLongText(ctx, retweetID); full != "" {
					retweetText = full
				}
			}
		}
		retweetText = weiboStripInlineIcons(retweetText)
		if origin != "" {
			rawHTML.WriteString("<p>转发 ")
			rawHTML.WriteString(escapeHTML("@" + origin))
			rawHTML.WriteString("：</p>")
		}
		rawHTML.WriteString(retweetText)
		if video := retweet.PageInfo.weiboVideoHTML(); video != "" {
			rawHTML.WriteString(video)
		}
	}
	if text != "" {
		rawHTML.WriteString(text)
	}
	// 视频帖：page_info 的 mp4 直链内联播放（正文 text 只有文字与图标）。
	if video := blog.PageInfo.weiboVideoHTML(); video != "" {
		rawHTML.WriteString(video)
	}
	// 图片：列表 text 通常已含九图缩略，pics[].large.url 是大图；去重后补齐。
	seen := map[string]bool{}
	for _, pic := range blog.Pics {
		media := strings.TrimSpace(pic.Large.URL)
		if media == "" {
			media = strings.TrimSpace(pic.URL)
		}
		if media == "" || seen[media] {
			continue
		}
		seen[media] = true
		rawHTML.WriteString(`<p><img src="`)
		rawHTML.WriteString(escapeHTML(media))
		rawHTML.WriteString(`" alt=""></p>`)
	}
	contentHTML, contentText, mediaURLs := fetch.SanitizeContent(rawHTML.String(), itemURL, base, token)
	item := fetch.FeedItem{
		GUID:        mid,
		URL:         itemURL,
		Title:       weiboItemTitle(text, itemAuthor),
		Author:      itemAuthor,
		ContentHTML: contentHTML,
		ContentText: contentText,
		MediaURLs:   mediaURLs,
	}
	if published, ok := weiboParseCreatedAt(blog.CreatedAt); ok {
		item.PublishedAt = published
		item.PublishedRaw = strings.TrimSpace(blog.CreatedAt)
	}
	return item, nil
}

// weiboItemTitle 生成列表标题：正文纯文本截断。
func weiboItemTitle(textHTML, author string) string {
	text := stripWeiboHTML(textHTML)
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	const maxTitle = 60
	if len(runes) > maxTitle {
		return author + "：" + string(runes[:maxTitle]) + "…"
	}
	if text == "" {
		return author + "的微博"
	}
	return author + "：" + text
}

func stripWeiboHTML(textHTML string) string {
	text := regexp.MustCompile(`(?s)<[^>]*>`).ReplaceAllString(textHTML, " ")
	return html.UnescapeString(text)
}

// weiboStripInlineIcons 剥掉微博 text 里 class=url-icon 的装饰图标 span
// （视频默认图标、表情图标、链接图标等，BUG-023）。img 带 alt 时用 alt
// 文本替代（如表情 [嘻嘻]），否则直接移除；随后的 surl-text 链接文字保留。
var weiboIconSpanPattern = regexp.MustCompile(`(?is)<span\s+class=["']url-icon["']\s*>\s*<img[^>]*>\s*(?:</span>)?`)

var weiboImgAltPattern = regexp.MustCompile(`(?is)alt=["']([^"']*)["']`)

func weiboStripInlineIcons(textHTML string) string {
	if !strings.Contains(textHTML, "url-icon") {
		return textHTML
	}
	return weiboIconSpanPattern.ReplaceAllStringFunc(textHTML, func(match string) string {
		alt := ""
		if sub := weiboImgAltPattern.FindStringSubmatch(match); sub != nil {
			alt = strings.TrimSpace(sub[1])
		}
		return escapeHTML(alt)
	})
}
