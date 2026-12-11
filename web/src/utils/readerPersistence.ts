import type { ReadStatusFilter, ReaderFilter } from '@/types/ui';

const FILTER_KEY = 'rill.reader.filter.v1';
const READ_FILTER_KEY = 'rill.reader.readFilter.v1';
const LAST_ITEM_KEY = 'rill.reader.lastItem.v1';
const VIEW_POSITION_KEY = 'rill.reader.viewPos.v1';
const VIEW_POSITION_LIMIT = 40;

const positiveId = (value: unknown): number | null => (
  typeof value === 'number' && Number.isInteger(value) && value > 0 ? value : null
);

const readJSON = (key: string): unknown => {
  try {
    const raw = window.localStorage.getItem(key);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
};

export const loadReaderFilter = (): ReaderFilter => {
  const value = readJSON(FILTER_KEY);
  if (!value || typeof value !== 'object') return { type: 'inbox' };
  const record = value as Record<string, unknown>;
  switch (record.type) {
    case 'inbox':
    case 'unread':
    case 'starred':
    case 'later':
    case 'notes':
    case 'read':
      return { type: record.type };
    case 'source': {
      const sourceId = positiveId(record.sourceId);
      return sourceId ? { type: 'source', sourceId } : { type: 'inbox' };
    }
    case 'folder': {
      const folderId = positiveId(record.folderId);
      return folderId ? { type: 'folder', folderId } : { type: 'inbox' };
    }
    default:
      return { type: 'inbox' };
  }
};

export const saveReaderFilter = (filter: ReaderFilter) => {
  try {
    window.localStorage.setItem(FILTER_KEY, JSON.stringify(filter));
  } catch {
    /* ignore storage errors */
  }
};

export const loadReadStatusFilter = (): ReadStatusFilter => {
  try {
    const value = window.localStorage.getItem(READ_FILTER_KEY);
    return value === 'unread' || value === 'read' ? value : 'all';
  } catch {
    return 'all';
  }
};

export const saveReadStatusFilter = (filter: ReadStatusFilter) => {
  try {
    window.localStorage.setItem(READ_FILTER_KEY, filter);
  } catch {
    /* ignore storage errors */
  }
};

export const loadLastItemId = (): number | null => {
  try {
    const value = Number(window.localStorage.getItem(LAST_ITEM_KEY));
    return Number.isInteger(value) && value > 0 ? value : null;
  } catch {
    return null;
  }
};

export const saveLastItemId = (id: number) => {
  try {
    if (Number.isInteger(id) && id > 0) window.localStorage.setItem(LAST_ITEM_KEY, String(id));
  } catch {
    /* ignore storage errors */
  }
};

const LAST_ITEM_MAP_KEY = 'rill.reader.lastItemByFilter';
const LAST_ITEM_MAP_LIMIT = 300;

const loadLastItemMap = (): Record<string, number> => {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(LAST_ITEM_MAP_KEY) ?? '{}');
    if (parsed && typeof parsed === 'object') return parsed as Record<string, number>;
  } catch {
    /* ignore storage errors */
  }
  return {};
};

// 每个视图（订阅源/分组/导航）记住最后打开的文章：PC 宽屏点回该视图时恢复到这一篇，
// 而不是总跳到列表第一篇。
export const saveLastItemForFilter = (key: string, itemId: number) => {
  if (!key || !(Number.isInteger(itemId) && itemId > 0)) return;
  try {
    const map = loadLastItemMap();
    map[key] = itemId;
    const entries = Object.entries(map).slice(-LAST_ITEM_MAP_LIMIT);
    window.localStorage.setItem(LAST_ITEM_MAP_KEY, JSON.stringify(Object.fromEntries(entries)));
  } catch {
    /* ignore storage errors */
  }
};

export const loadLastItemForFilter = (key: string): number | null => {
  if (!key) return null;
  return positiveId(loadLastItemMap()[key]);
};

export const clearReaderPersistence = () => {
  try {
    window.localStorage.removeItem(FILTER_KEY);
    window.localStorage.removeItem(READ_FILTER_KEY);
    window.localStorage.removeItem(LAST_ITEM_KEY);
    window.localStorage.removeItem(LAST_ITEM_MAP_KEY);
  } catch {
    /* ignore storage errors */
  }
};

// REQ-049：每个视图（全部/未读/收藏/源/分组…）记住浏览与滑动位置。
// anchor 是视口顶部的条目 ID：跨页恢复时以它为锚点续翻分页，比裸 offset
// 稳定（列表高度会因图片加载/去重合并浮动）。
export interface ViewPosition {
  offset: number;
  anchor: number | null;
  /** 锚点条目顶部相对列表容器顶部的偏移（负值=已滚过一部分），恢复时精确定位。 */
  anchorDelta?: number;
  /** 离开时是否已贴底：恢复时续翻到真实底部，而不是停在锚点。 */
  atBottom?: boolean;
  ts: number;
}

export const readerViewKey = (filter: ReaderFilter): string => {
  switch (filter.type) {
    case 'source':
      return `source:${filter.sourceId}`;
    case 'folder':
      return `folder:${filter.folderId}`;
    default:
      return filter.type;
  }
};

const loadViewPositions = (): Record<string, ViewPosition> => {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(VIEW_POSITION_KEY) ?? '{}');
    if (parsed && typeof parsed === 'object') return parsed as Record<string, ViewPosition>;
  } catch {
    /* ignore storage errors */
  }
  return {};
};

export const saveViewPosition = (key: string, position: ViewPosition) => {
  if (!key || (!Number.isFinite(position.offset) && !position.anchor)) return;
  try {
    const positions = loadViewPositions();
    // ts 用于淘汰最旧的视图；测试可显式传入合成时间。
    const anchorDelta = Number(position.anchorDelta);
    positions[key] = {
      offset: position.offset,
      anchor: position.anchor,
      anchorDelta: Number.isFinite(anchorDelta) ? Math.round(anchorDelta) : 0,
      atBottom: position.atBottom === true,
      ts: position.ts > 0 ? position.ts : Date.now(),
    };
    const entries = Object.entries(positions)
      .sort((a, b) => (b[1].ts ?? 0) - (a[1].ts ?? 0))
      .slice(0, VIEW_POSITION_LIMIT);
    window.localStorage.setItem(VIEW_POSITION_KEY, JSON.stringify(Object.fromEntries(entries)));
  } catch {
    /* ignore storage errors */
  }
};

export const loadViewPosition = (key: string): ViewPosition | null => {
  const positions = loadViewPositions();
  const position = positions[key];
  if (!position || typeof position !== 'object') return null;
  const offset = Number(position.offset);
  const anchor = positiveId(position.anchor);
  if (!Number.isFinite(offset) && !anchor) return null;
  const anchorDelta = Number(position.anchorDelta);
  return {
    offset: Number.isFinite(offset) ? offset : 0,
    anchor,
    anchorDelta: Number.isFinite(anchorDelta) ? anchorDelta : 0,
    atBottom: position.atBottom === true,
    ts: Number(position.ts) || 0,
  };
};
