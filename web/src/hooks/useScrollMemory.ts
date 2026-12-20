import { useEffect, useLayoutEffect, useRef } from 'react';

const STORAGE_KEY = 'rill.pageScroll.v1';
const STORAGE_LIMIT = 60;

interface StoredScroll {
  offset: number;
  ts: number;
}

const readAll = (): Record<string, StoredScroll> => {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(STORAGE_KEY) ?? '{}');
    if (parsed && typeof parsed === 'object') return parsed as Record<string, StoredScroll>;
  } catch {
    /* ignore storage errors */
  }
  return {};
};

/** 按页面作用域保存滚动位置；与阅读列表的视图位置分开，避免互相覆盖。 */
export const savePageScroll = (key: string, offset: number) => {
  if (!key || !Number.isFinite(offset)) return;
  try {
    const all = readAll();
    all[key] = { offset: Math.max(0, Math.round(offset)), ts: Date.now() };
    const entries = Object.entries(all)
      .sort((a, b) => (b[1].ts ?? 0) - (a[1].ts ?? 0))
      .slice(0, STORAGE_LIMIT);
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(Object.fromEntries(entries)));
  } catch {
    /* ignore storage errors */
  }
};

export const loadPageScroll = (key: string): number => {
  const entry = readAll()[key];
  const offset = Number(entry?.offset);
  return Number.isFinite(offset) && offset > 0 ? offset : 0;
};

export const clearPageScroll = (key?: string) => {
  try {
    if (!key) {
      window.localStorage.removeItem(STORAGE_KEY);
      return;
    }
    const all = readAll();
    delete all[key];
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(all));
  } catch {
    /* ignore storage errors */
  }
};

interface ScrollMemoryOptions {
  /** 数据已渲染完成后再恢复，避免骨架屏高度不足把位置夹到顶部。 */
  ready?: boolean;
  /** 搜索/临时视图不恢复，也不覆盖原位置。 */
  enabled?: boolean;
}

/**
 * 记忆某个滚动容器的位置。适用于移动端底部导航切换后重新挂载的页面：
 * 返回页面时先恢复上次 offset，内容还没加载够时继续等下一帧/尺寸变化。
 */
export const useScrollMemory = <T extends HTMLElement>(
  key: string,
  { ready = true, enabled = true }: ScrollMemoryOptions = {},
) => {
  const ref = useRef<T>(null);
  const keyRef = useRef(key);
  const armedRef = useRef(false);
  const restoredKeyRef = useRef('');
  const lastOffsetRef = useRef(0);
  const saveTimerRef = useRef<number | null>(null);
  keyRef.current = key;

  // 滚动时防抖落盘；离开页面时再立即写一次。
  useLayoutEffect(() => {
    const element = ref.current;
    if (!element || !enabled) return undefined;
    const flush = () => {
      if (saveTimerRef.current !== null) {
        window.clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      if (!armedRef.current) return;
      savePageScroll(key, element.scrollTop);
    };
    const onScroll = () => {
      if (!armedRef.current) return;
      lastOffsetRef.current = element.scrollTop;
      if (saveTimerRef.current !== null) window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = window.setTimeout(() => {
        saveTimerRef.current = null;
        if (keyRef.current !== key) return;
        savePageScroll(key, lastOffsetRef.current);
      }, 260);
    };
    element.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('pagehide', flush);
    return () => {
      element.removeEventListener('scroll', onScroll);
      window.removeEventListener('pagehide', flush);
      flush();
    };
  }, [enabled, key, ready]);

  // 等目标容器有足够高度后恢复；只恢复一次，避免数据分页刷新时把用户拉回顶部。
  useEffect(() => {
    const element = ref.current;
    if (!element || !enabled) return undefined;
    if (restoredKeyRef.current === key) return undefined;
    armedRef.current = false;
    const target = loadPageScroll(key);
    if (target <= 0) {
      element.scrollTop = 0;
      lastOffsetRef.current = 0;
      const frame = window.requestAnimationFrame(() => {
        restoredKeyRef.current = key;
        armedRef.current = true;
      });
      return () => window.cancelAnimationFrame(frame);
    }

    let cancelled = false;
    let frame = 0;
    let attempts = 0;
    const startedAt = Date.now();
    const restore = () => {
      if (cancelled || keyRef.current !== key) return;
      // scrollHeight 会强制同步布局。内容多时每帧读一次会把恢复过程拖成卡顿，
      // 这里每 3 帧读一次，并用 requestAnimationFrame 让出主线程。
      attempts += 1;
      if (attempts % 3 === 1) {
        const max = Math.max(0, element.scrollHeight - element.clientHeight);
        const waited = Date.now() - startedAt;
        if ((ready && max > 0) || max + 2 >= target || waited > 1200) {
          element.scrollTop = Math.min(target, max);
          lastOffsetRef.current = element.scrollTop;
          frame = window.requestAnimationFrame(() => {
            if (!cancelled && keyRef.current === key) {
              restoredKeyRef.current = key;
              armedRef.current = true;
            }
          });
          return;
        }
      }
      frame = window.requestAnimationFrame(restore);
    };
    frame = window.requestAnimationFrame(restore);
    return () => {
      cancelled = true;
      window.cancelAnimationFrame(frame);
    };
  }, [enabled, key, ready]);

  return ref;
};
