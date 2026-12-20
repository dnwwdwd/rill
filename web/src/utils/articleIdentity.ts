// Article identity helpers shared by the reader list. Feeds often hand out the
// same article under different tracking parameters (utm_*, chksm, scene) or a
// rotated WeChat long link (__biz/mid/idx stay stable while chksm changes).
// Keep this in sync with server/internal/server/item_dedupe.go.

const TRACKING_PARAMS = new Set([
  'ref', 'ref_src', 'ref_url', 'chksm', 'scene', 'subscene', 'ascene', 'from',
  'isappinstalled', 'clicktime', 'enterid', 'sessionid', 'devicetype', 'nettype',
  'exportkey', 'pass_ticket', 'wx_header', 'mpshare', 'srcid', 'share_source',
  'share_media', 'spm', 'fbclid', 'gclid',
]);

const WECHAT_HOST = 'mp.weixin.qq.com';

export const normalizeTitleKey = (title: string): string => title
  // X 推文标题常把 t.co/短链展开成完整 URL（BUG-024 同因），先把 URL 剔除，
  // 公众号/X 等跨渠道同文标题才能对齐（服务端 normalizeArticleTitleKey 未做
  // 此剥离，它的标题键只用于同源刷新去重，URL 键已覆盖）。
  .replace(/https?:\/\/\S+/gi, '')
  .toLowerCase()
  .replace(/[\s\p{P}\p{S}]+/gu, '');

/**
 * Canonical URL key for same-article comparison, or null when the URL cannot
 * be parsed. Mirrors backend normalizeArticleURLKey: no fragment, no trailing
 * slash, http -> https, tracking params dropped, WeChat long links reduced to
 * __biz + mid + idx (idx defaults to 1).
 */
export const canonicalArticleURLKey = (raw?: string | null): string | null => {
  const value = raw?.trim();
  if (!value) return null;
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return null;
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return null;
  url.hash = '';
  if (url.hostname.toLowerCase() === WECHAT_HOST) {
    const biz = url.searchParams.get('__biz')?.trim();
    const mid = url.searchParams.get('mid')?.trim();
    const idx = url.searchParams.get('idx')?.trim();
    if (biz && mid) {
      const canonical = new URLSearchParams({
        __biz: biz,
        mid,
        idx: idx || '1',
      });
      return `https://${WECHAT_HOST}/s?${canonical.toString()}`;
    }
    const path = url.pathname.replace(/\/$/, '');
    if (path.startsWith('/s/')) return `https://${WECHAT_HOST}${path}`;
  }
  for (const key of [...url.searchParams.keys()]) {
    const lower = key.toLowerCase();
    if (lower.startsWith('utm_') || TRACKING_PARAMS.has(lower)) url.searchParams.delete(key);
  }
  url.protocol = 'https:';
  url.hostname = url.hostname.toLowerCase();
  url.pathname = url.pathname.replace(/\/$/, '') || '/';
  return url.toString().replace(/\/$/, '');
};
