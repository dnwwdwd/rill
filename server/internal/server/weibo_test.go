package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"rill/internal/fetch"
)

// weiboFakeTransport 模拟 genvisitor2 / getIndex / statuses/show / n/{昵称}。
type weiboFakeTransport struct {
	genvisitorCalls int
	getIndexCalls   int
	showCalls       int
	// getIndexFailures：前 N 次 getIndex 返回 ok:-100（风控），之后成功。
	getIndexFailures int
	// followRedirects：把 t.cn 短链 302 到 /u/{uid}（模拟真实短链）。
	followRedirects bool
	cookie          string
}

func (t *weiboFakeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	url := request.URL
	switch {
	case strings.Contains(url.Host, "visitor.passport.weibo.cn"):
		t.genvisitorCalls++
		t.cookie = "SUB=fake-sub-" + strconv.Itoa(t.genvisitorCalls) + "; SUBP=fake-subp"
		body := `gen_callback({"retcode":20000000,"data":{"sub":"fake-sub-` + strconv.Itoa(t.genvisitorCalls) + `","subp":"fake-subp"}})`
		return plainJSONResponse(http.StatusOK, body), nil
	case strings.HasSuffix(url.Path, "/api/container/getIndex"):
		t.getIndexCalls++
		if t.getIndexCalls <= t.getIndexFailures {
			return plainJSONResponse(http.StatusOK, `{"ok":-100,"msg":"systemurity"}`), nil
		}
		payload := map[string]any{
			"ok": 1,
			"data": map[string]any{
				"userInfo": map[string]any{
					"id":                2803301701,
					"screen_name":       "测试博主",
					"profile_image_url": "https://tva1.sinaimg.cn/crop.0.0.50.50.50/abc.jpg",
					"avatar_hd":         "https://tva1.sinaimg.cn/crop.0.0.180.180.180/abc.jpg",
				},
				"cards": []any{
					map[string]any{
						"mblog": map[string]any{
							"id": 51234567890, "bid": "PkAbC1234",
							"created_at": "Sat Nov 21 19:09:45 +0800 2026",
							"text":       `<a href="https://m.weibo.cn">第一条</a>微博内容`,
							"user":       map[string]any{"screen_name": "测试博主"},
							"pics": []any{
								map[string]any{"large": map[string]any{"url": "https://wx1.sinaimg.cn/large/aaa.jpg"}},
							},
						},
					},
					map[string]any{
						"mblog": map[string]any{
							"id": 51234567891, "bid": "PkAbC5678",
							"created_at": "Fri Nov 20 15:40:55 +0800 2026",
							"text":       "长文摘要",
							"isLongText": true,
							"user":       map[string]any{"screen_name": "测试博主"},
							"retweeted_status": map[string]any{
								"id": 51234567800, "bid": "RtWbC0001",
								"text": "被转发的内容",
								"user": map[string]any{"screen_name": "原作者"},
							},
						},
					},
					// BUG-023：视频帖正文内嵌微博默认视频图标（url-icon span），
					// 不能当成正文图片缓存/列表封面；链接卡片的 surl-text 保留。
					map[string]any{
						"mblog": map[string]any{
							"id": 51234567892, "bid": "PkAbC9012",
							"created_at": "Thu Nov 19 10:00:00 +0800 2026",
							"text":       `发个视频。<a href="https://video.weibo.com/show?fid=1034:1" data-hide=""><span class='url-icon'><img style='width: 1rem;height: 1rem' src='https://h5.sinaimg.cn/upload/2015/09/25/3/timeline_card_small_video_default.png'></span><span class="surl-text">测试博主的微博视频</span></a>`,
							"user":       map[string]any{"screen_name": "测试博主"},
							// REQ-058：视频帖 page_info 的 mp4 直链与封面帧。
							"page_info": map[string]any{
								"type":     "video",
								"page_pic": map[string]any{"url": "https://wb.cover/pic.jpg"},
								"media_info": map[string]any{
									"streaming_url": "https://video.weibo.com/media/clip.mp4?label=hd",
									"mp4_hd_url":    "https://video.weibo.com/media/hd.mp4",
									"mp4_sd_url":    "https://video.weibo.com/media/sd.mp4",
								},
							},
						},
					},
				},
			},
		}
		encoded, _ := json.Marshal(payload)
		return plainJSONResponse(http.StatusOK, string(encoded)), nil
	case strings.HasSuffix(url.Path, "/statuses/show"):
		t.showCalls++
		payload := map[string]any{
			"ok": 1,
			"data": map[string]any{
				"id": 51234567891, "bid": "PkAbC5678",
				"text": "长文全文内容",
				"user": map[string]any{"screen_name": "测试博主"},
			},
		}
		encoded, _ := json.Marshal(payload)
		return plainJSONResponse(http.StatusOK, string(encoded)), nil
	case url.Host == "t.cn" || strings.HasPrefix(url.Path, "/t/"):
		if !t.followRedirects {
			return plainJSONResponse(http.StatusNotFound, `{"error":"t.cn disabled"}`), nil
		}
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"https://m.weibo.cn/u/2803301701"}},
			Body:       http.NoBody,
			Request:    request,
		}, nil
	case strings.HasPrefix(url.Path, "/n/"): // 302 昵称解析（fetcher 跟随重定向，最终 URL 落在 /u/{uid}）。
		response := &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"/u/2803301701"}},
			Body:       http.NoBody,
			Request:    request,
		}
		return response, nil
	case url.Path == "/u/2803301701":
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(strings.NewReader("<html><body>profile</body></html>")),
			Request:    request,
		}, nil
	}
	return plainJSONResponse(http.StatusNotFound, `{"error":"not found: `+url.Path+`"}`), nil
}

func plainJSONResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    &http.Request{URL: &url.URL{}},
	}
}

func newWeiboTestApp(t *testing.T, transport *weiboFakeTransport) *App {
	t.Helper()
	app := &App{
		weiboBase:        "https://m.weibo.cn",
		weiboVisitorBase: "https://visitor.passport.weibo.cn",
		fetcher: &fetch.Client{
			HTTP:          &http.Client{Transport: transport},
			MaxBodyBytes:  20 << 20,
			MaxRedirects:  3,
			RequestTimout: 5 * time.Second,
		},
		nowFn: func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) },
	}
	return app
}

func TestWeiboCookieFromBody(t *testing.T) {
	cookie := weiboCookieFromBody([]byte(`gen_callback({"retcode":20000000,"data":{"sub":"s1","subp":"p1"}})`))
	if cookie != "SUB=s1; SUBP=p1" {
		t.Fatalf("weiboCookieFromBody = %q", cookie)
	}
	if weiboCookieFromBody([]byte(`gen_callback({"retcode":500})`)) != "" {
		t.Fatal("missing sub/subp should produce empty cookie")
	}
}

func TestFetchWeibo(t *testing.T) {
	transport := &weiboFakeTransport{}
	app := newWeiboTestApp(t, transport)
	result, err := app.fetchWeibo(context.Background(), dbSource{
		Source:    Source{Name: "测试博主", FeedURL: "weibo://user/2803301701"},
		FeedToken: "tok",
	})
	if err != nil {
		t.Fatalf("fetchWeibo: %v", err)
	}
	if result.Title != "测试博主的微博" || result.Link != "https://weibo.com/2803301701/" {
		t.Fatalf("unexpected feed meta: %+v", result)
	}
	if result.IconURL != "https://tva1.sinaimg.cn/crop.0.0.180.180.180/abc.jpg" {
		t.Fatalf("unexpected icon: %s", result.IconURL)
	}
	if len(result.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(result.Items))
	}
	first := result.Items[0]
	if first.GUID != "51234567890" || first.URL != "https://m.weibo.cn/status/PkAbC1234" {
		t.Fatalf("unexpected guid/url: %+v", first)
	}
	if first.Author != "测试博主" {
		t.Fatalf("unexpected author: %s", first.Author)
	}
	if !strings.Contains(first.Title, "第一条") {
		t.Fatalf("unexpected title: %q", first.Title)
	}
	// 图片重写为媒体代理（/media/{token}/{hash}）并登记 media URL。
	foundProxy := false
	for _, media := range first.MediaURLs {
		if strings.Contains(media, "sinaimg.cn/large/aaa.jpg") {
			foundProxy = true
		}
	}
	if !foundProxy {
		t.Fatalf("media urls missing pic: %v", first.MediaURLs)
	}
	if !strings.Contains(first.ContentHTML, "/media/tok/") {
		t.Fatalf("content html should use media proxy: %q", first.ContentHTML)
	}
	// 长文：抓全文；转发：标注原作者。
	second := result.Items[1]
	if transport.showCalls != 1 {
		t.Fatalf("long text fetch calls = %d, want 1", transport.showCalls)
	}
	if !strings.Contains(second.ContentHTML, "长文全文内容") {
		t.Fatalf("long text not expanded: %q", second.ContentHTML)
	}
	if !strings.Contains(second.ContentHTML, "@原作者") {
		t.Fatalf("retweet attribution missing: %q", second.ContentHTML)
	}
	published, _ := weiboParseCreatedAt("Sat Nov 21 19:09:45 +0800 2026")
	if !first.PublishedAt.Equal(published) {
		t.Fatalf("unexpected published: %v", first.PublishedAt)
	}
	// BUG-023：视频默认图标不得进入正文/媒体；链接卡片文字保留。
	third := result.Items[2]
	if strings.Contains(third.ContentHTML, "timeline_card_small_video_default") {
		t.Fatalf("default video icon leaked into content: %q", third.ContentHTML)
	}
	if len(third.MediaURLs) != 0 {
		t.Fatalf("video icon should not become media: %v", third.MediaURLs)
	}
	if !strings.Contains(third.ContentHTML, "测试博主的微博视频") {
		t.Fatalf("surl-text dropped: %q", third.ContentHTML)
	}
	// REQ-058：page_info 视频内联播放（streaming_url 优先，封面作 poster），
	// 视频地址不进媒体列表、不落媒体代理。
	if !strings.Contains(third.ContentHTML, `<video src="https://video.weibo.com/media/clip.mp4?label=hd" controls="" playsinline="" poster="https://wb.cover/pic.jpg"`) {
		t.Fatalf("inline video missing: %q", third.ContentHTML)
	}
	if !strings.Contains(third.ContentHTML, `poster="https://wb.cover/pic.jpg"`) {
		t.Fatalf("video poster missing: %q", third.ContentHTML)
	}
	for _, media := range third.MediaURLs {
		if strings.Contains(media, ".mp4") {
			t.Fatalf("video must not enter media list: %v", third.MediaURLs)
		}
	}
	if strings.Contains(third.ContentHTML, "/media/tok/") {
		t.Fatalf("video must not be proxied: %q", third.ContentHTML)
	}
}

func TestFetchWeiboRiskRetry(t *testing.T) {
	transport := &weiboFakeTransport{getIndexFailures: 2}
	app := newWeiboTestApp(t, transport)
	result, err := app.fetchWeibo(context.Background(), dbSource{
		Source:    Source{Name: "测试博主", FeedURL: "weibo://user/2803301701"},
		FeedToken: "tok",
	})
	if err != nil {
		t.Fatalf("fetchWeibo with risk control: %v", err)
	}
	if len(result.Items) == 0 {
		t.Fatal("no items after retry")
	}
	if transport.getIndexCalls != 3 || transport.genvisitorCalls < 3 {
		t.Fatalf("retry bookkeeping: getIndex=%d genvisitor=%d", transport.getIndexCalls, transport.genvisitorCalls)
	}
}

func TestSearchWeiboCreators(t *testing.T) {
	transport := &weiboFakeTransport{}
	app := newWeiboTestApp(t, transport)
	candidates, err := app.searchWeiboCreators(context.Background(), "测试博主")
	if err != nil {
		t.Fatalf("searchWeiboCreators: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("candidates = %d, want 1", len(candidates))
	}
	candidate := candidates[0]
	if candidate.Platform != "weibo" || candidate.Match != "exact" || candidate.Partial != true {
		t.Fatalf("unexpected candidate: %+v", candidate)
	}
	if candidate.FeedURL != "weibo://user/2803301701" || candidate.Name != "测试博主" {
		t.Fatalf("unexpected candidate meta: %+v", candidate)
	}
}

// 链接解析的候选不带 partial：前端对唯一且非 partial 的候选直接创建，
// 不弹确认列表（2026-12-14 用户决策）。
func TestWeiboLinkCandidateNotPartial(t *testing.T) {
	transport := &weiboFakeTransport{}
	app := newWeiboTestApp(t, transport)
	candidates, _, err := app.resolveWeiboRef(context.Background(), weiboRef{UID: "2803301701"})
	if err != nil || len(candidates) != 1 {
		t.Fatalf("resolveWeiboRef: %v", err)
	}
	if candidates[0].Partial {
		t.Fatalf("link candidate should not be partial: %+v", candidates[0])
	}
	if !strings.Contains(candidates[0].Note, "非全量") {
		t.Fatalf("limit note missing: %q", candidates[0].Note)
	}
}

func TestWeiboVisitorCookieCaching(t *testing.T) {
	transport := &weiboFakeTransport{}
	app := newWeiboTestApp(t, transport)
	first, err := app.weiboVisitorCookie(context.Background(), false)
	if err != nil {
		t.Fatalf("visitor cookie: %v", err)
	}
	second, err := app.weiboVisitorCookie(context.Background(), false)
	if err != nil {
		t.Fatalf("visitor cookie cached: %v", err)
	}
	if first != second || transport.genvisitorCalls != 1 {
		t.Fatalf("cookie not cached: %q/%q calls=%d", first, second, transport.genvisitorCalls)
	}
	renewed, err := app.weiboVisitorCookie(context.Background(), true)
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	if renewed == first || transport.genvisitorCalls != 2 {
		t.Fatalf("renew did not fetch new cookie: %q calls=%d", renewed, transport.genvisitorCalls)
	}
}

func TestWeiboProfileMetaMissingAccount(t *testing.T) {
	app := newWeiboTestApp(t, &weiboFakeTransport{})
	// 用一个永不返回 userInfo 的响应：直接给 getIndex 返回空 cards + 空 userInfo。
	app.fetcher.HTTP.Transport = roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		return plainJSONResponse(http.StatusOK, `{"ok":1,"data":{"userInfo":{},"cards":[]}}`), nil
	})
	if _, err := app.weiboProfileMeta(context.Background(), "2803301701"); err == nil {
		t.Fatal("expected error for missing account")
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

// 回归：resolveSourceInput 对微博主机链接必须先本地解析，
// 不能先跟随重定向（weibo.com 会把访客重定向到登录页导致解析失败）。
func TestResolveSourceInputWeiboHostLinks(t *testing.T) {
	transport := &weiboFakeTransport{}
	app := newWeiboTestApp(t, transport)
	for _, input := range []string{
		"https://weibo.com/u/2803301701",
		"https://m.weibo.cn/u/2803301701",
		"https://m.weibo.cn/profile/2803301701",
		"weibo://user/2803301701",
		"https://m.weibo.cn/n/%E4%BA%BA%E6%B0%91%E6%97%A5%E6%8A%A5",
	} {
		candidates, recognized, err := app.resolveSourceInput(context.Background(), input)
		if err != nil || !recognized || len(candidates) != 1 {
			t.Fatalf("resolveSourceInput(%q) = (%+v, %v, %v)", input, candidates, recognized, err)
		}
		if candidates[0].Platform != "weibo" || candidates[0].FeedURL != "weibo://user/2803301701" {
			t.Fatalf("resolveSourceInput(%q) = %+v", input, candidates[0])
		}
	}
	// t.cn 短链：本地解析失败时跟随重定向。
	transport.followRedirects = true
	candidates, recognized, err := app.resolveSourceInput(context.Background(), "https://t.cn/RpwSofKOl")
	if err != nil || !recognized || len(candidates) != 1 || candidates[0].FeedURL != "weibo://user/2803301701" {
		t.Fatalf("t.cn resolve = (%+v, %v, %v)", candidates, recognized, err)
	}
}
