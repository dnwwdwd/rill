// REQ-059：X 源昵称显示辅助。昵称来自后端抓取时解析的 feed 频道标题
// （sources.x_nickname），关闭设置或未抓到昵称时回退用户名（@handle）。

const X_FEED_HOST_PATTERN = /https:\/\/(api\.)?fxtwitter.com\//i;

export const isXFeed = (source: { kind: string; feed_url: string }): boolean =>
  source.kind === 'x' || X_FEED_HOST_PATTERN.test(source.feed_url);

export const xDisplayName = (
  name: string,
  nickname: string | undefined,
  enabled: boolean,
): string => (enabled && nickname ? nickname : name);

export const sourceDisplayName = (
  source: { kind: string; name: string; feed_url: string; x_nickname?: string },
  enabled: boolean,
): string => (isXFeed(source) ? xDisplayName(source.name, source.x_nickname, enabled) : source.name);

// 条目头部的源名：优先用 sourcesStore 里的完整源（含昵称），缺失回退 summary 源名。
export const itemSourceDisplayName = (
  summarySource: { id: number; name: string },
  sources: Array<{ id: number; kind: string; name: string; feed_url: string; x_nickname?: string }>,
  enabled: boolean,
): string => {
  const list = Array.isArray(sources) ? sources : [];
  const source = list.find((entry) => entry.id === summarySource.id);
  return source ? sourceDisplayName(source, enabled) : summarySource.name;
};

// FxTwitter Feed 地址里的 handle：fxtwitter.com/{handle}/feed.xml。
export const xHandleFromFeedURL = (feedURL: string): string | null => {
  const match = feedURL.match(/^https:\/\/(?:api\.)?fxtwitter.com\/([A-Za-z0-9_]{1,15})\/(?:feed|media)\.(?:xml|atom\.xml)/i);
  return match ? match[1] : null;
};

// 「转推自 @handle」：被转推作者是已订阅源且已抓到昵称时显示昵称，否则回退 handle。
export const xRepostDisplayName = (
  handle: string,
  sources: Array<{ kind: string; feed_url: string; x_nickname?: string }>,
  enabled: boolean,
): string => {
  if (!enabled || !Array.isArray(sources)) return handle;
  const lower = handle.toLowerCase();
  for (const source of sources) {
    if (!source.x_nickname) continue;
    if (xHandleFromFeedURL(source.feed_url)?.toLowerCase() === lower) return source.x_nickname;
  }
  return handle;
};
