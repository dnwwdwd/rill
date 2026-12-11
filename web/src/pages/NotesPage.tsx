import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { api } from '@/api/client';
import type { ItemNote, NoteEntry } from '@/api/types';
import { MobileTopbar } from '@/components/layout/MobileTopbar';
import {
  Button,
  EmptyState,
  Icon,
  PageHeader,
  SearchField,
  Segmented,
} from '@/components/ui';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { useScrollMemory } from '@/hooks/useScrollMemory';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useReaderStore } from '@/stores/readerStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { formatListTime } from '@/utils/date';
import { cx } from '@/utils/cx';

const PAGE_SIZE = 30;
const NOTES_VIEW_KEY = 'rill.notes.view.v1';

type ColorFilter = 'all' | ItemNote['color'];

const loadNotesView = (): { color: ColorFilter; sourceId: number } => {
  try {
    const raw = JSON.parse(window.localStorage.getItem(NOTES_VIEW_KEY) ?? '{}') as { color?: unknown; sourceId?: unknown };
    const color = raw.color === 'yellow' || raw.color === 'green' || raw.color === 'blue' || raw.color === 'pink'
      ? raw.color
      : 'all';
    const sourceId = Number(raw.sourceId);
    return { color, sourceId: Number.isInteger(sourceId) && sourceId > 0 ? sourceId : 0 };
  } catch {
    return { color: 'all', sourceId: 0 };
  }
};

const COLOR_OPTIONS: Array<{ value: ColorFilter; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'yellow', label: '黄色' },
  { value: 'green', label: '绿色' },
  { value: 'blue', label: '蓝色' },
  { value: 'pink', label: '粉色' },
];

interface NoteGroup {
  key: 'today' | 'yesterday' | 'earlier';
  label: string;
  notes: NoteEntry[];
}

const groupByDay = (notes: NoteEntry[]): NoteGroup[] => {
  const startOfToday = new Date();
  startOfToday.setHours(0, 0, 0, 0);
  const today = startOfToday.getTime();
  const yesterday = today - 24 * 60 * 60 * 1000;
  const groups: NoteGroup[] = [
    { key: 'today', label: '今天', notes: [] },
    { key: 'yesterday', label: '昨天', notes: [] },
    { key: 'earlier', label: '更早', notes: [] },
  ];
  const byKey = new Map(groups.map((group) => [group.key, group]));
  for (const note of notes) {
    const time = Date.parse(note.created_at);
    const key: NoteGroup['key'] = time >= today ? 'today' : time >= yesterday ? 'yesterday' : 'earlier';
    byKey.get(key)?.notes.push(note);
  }
  return groups.filter((group) => group.notes.length > 0);
};

const NoteCard = ({ note, onOpen }: { note: NoteEntry; onOpen: (note: NoteEntry) => void }) => (
  <article
    className={cx('note-card', `is-${note.color}`)}
    role="link"
    tabIndex={0}
    aria-label={`打开文章：${note.item_title}`}
    onClick={() => onOpen(note)}
    onKeyDown={(event) => {
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        onOpen(note);
      }
    }}
  >
    {note.quote ? <blockquote className="note-card-quote">{note.quote}</blockquote> : null}
    {note.note ? <p className="note-card-copy">{note.note}</p> : null}
    <footer className="note-card-foot">
      <span className="note-card-source">{note.source_name}</span>
      <span className="note-card-title">{note.item_title}</span>
      <time className="note-card-time" dateTime={note.created_at}>{formatListTime(note.created_at)}</time>
      <Icon name="arrow-up-right" size={13} />
    </footer>
  </article>
);

export const NotesPage = () => {
  const navigate = useNavigate();
  const isMobile = useMediaQuery('(max-width: 760px)');
  const stats = useReaderStore((state) => state.stats);
  const sources = useSourcesStore((state) => state.sources);
  const initialView = useMemo(loadNotesView, []);
  const [query, setQuery] = useState('');
  const [color, setColor] = useState<ColorFilter>(initialView.color);
  const [sourceId, setSourceId] = useState(initialView.sourceId);
  const debouncedQuery = useDebouncedValue(query, 280);
  const [notes, setNotes] = useState<NoteEntry[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const scrollRef = useScrollMemory<HTMLDivElement>(`notes:${color}:${sourceId}`, { ready: !loading });

  useEffect(() => {
    try {
      window.localStorage.setItem(NOTES_VIEW_KEY, JSON.stringify({ color, sourceId }));
    } catch {
      /* ignore storage errors */
    }
  }, [color, sourceId]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void api.listNotes({
      q: debouncedQuery.trim() || undefined,
      color: color === 'all' ? undefined : color,
      source_id: sourceId || undefined,
      limit: PAGE_SIZE,
    }).then((page) => {
      if (cancelled) return;
      setNotes(page.notes);
      setNextCursor(page.next_cursor);
    }).catch((reason: unknown) => {
      if (cancelled) return;
      setNotes([]);
      setNextCursor(null);
      setError(reason instanceof Error ? reason.message : '笔记加载失败');
    }).finally(() => {
      if (!cancelled) setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, [color, debouncedQuery, reloadKey, sourceId]);

  const loadMore = async () => {
    if (!nextCursor || loadingMore) return;
    setLoadingMore(true);
    setError(null);
    try {
      const page = await api.listNotes({
        q: debouncedQuery.trim() || undefined,
        color: color === 'all' ? undefined : color,
        source_id: sourceId || undefined,
        cursor: nextCursor,
        limit: PAGE_SIZE,
      });
      setNotes((current) => [...current, ...page.notes]);
      setNextCursor(page.next_cursor);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : '笔记加载失败');
    } finally {
      setLoadingMore(false);
    }
  };

  const openNote = (note: NoteEntry) => {
    navigate(`/items/${note.item_id}`);
  };

  const groups = useMemo(() => groupByDay(notes), [notes]);
  const filtered = query.trim() !== '' || color !== 'all' || sourceId !== 0;
  const empty = !loading && !error && notes.length === 0;

  return (
    <>
      {isMobile ? <MobileTopbar title="笔记" backTo="/" /> : null}
      <div className="main-pane notes-screen">
        <PageHeader
          eyebrow="阅读"
          title="笔记"
          icon="pencil"
          meta={`共 ${stats.notes} 条`}
          actions={(
            <div className="notes-tools">
              <Segmented
                options={COLOR_OPTIONS}
                value={color}
                onChange={setColor}
                ariaLabel="按高亮颜色筛选"
              />
              <select
                className="notes-source-filter"
                value={sourceId}
                onChange={(event) => setSourceId(Number(event.target.value))}
                aria-label="按订阅源筛选"
              >
                <option value={0}>全部来源</option>
                {sources.map((source) => (
                  <option key={source.id} value={source.id}>{source.name}</option>
                ))}
              </select>
              <SearchField
                value={query}
                onChange={setQuery}
                placeholder="搜索摘录、笔记、文章或来源"
                ariaLabel="搜索笔记"
                className="notes-search"
              />
            </div>
          )}
        />
        <div className="page-scroll notes-scroll" ref={scrollRef}>
          {error ? (
            <div className="notes-empty">
              <EmptyState
                icon="alert-circle"
                title="笔记加载失败"
                description={error}
                action={<Button size="sm" icon="refresh" onClick={() => setReloadKey((value) => value + 1)}>重试</Button>}
              />
            </div>
          ) : null}

          {loading && notes.length === 0 ? (
            <div className="notes-grid" aria-label="正在加载笔记">
              {Array.from({ length: 6 }, (_, index) => (
                <div className="note-card note-skeleton" key={index}>
                  <span /><span /><span />
                </div>
              ))}
            </div>
          ) : null}

          {empty ? (
            <div className="notes-empty">
              <EmptyState
                icon="pencil"
                title={filtered ? '没有匹配的笔记' : '还没有笔记'}
                description={filtered
                  ? '换个关键词、颜色或来源再试。'
                  : '在正文里选中文字，或点击「添加」，摘录和想法会汇总到这里。'}
                action={filtered
                  ? <Button size="sm" onClick={() => { setQuery(''); setColor('all'); setSourceId(0); }}>清除筛选</Button>
                  : <Button size="sm" onClick={() => navigate('/')}>去阅读</Button>}
              />
            </div>
          ) : null}

          {groups.map((group) => (
            <section className="notes-group" key={group.key}>
              <h2 className="notes-group-title">{group.label}</h2>
              <div className="notes-grid">
                {group.notes.map((note) => (
                  <NoteCard key={`${note.item_id}-${note.id}`} note={note} onOpen={openNote} />
                ))}
              </div>
            </section>
          ))}

          {nextCursor ? (
            <div className="notes-more">
              <Button size="sm" disabled={loadingMore} onClick={() => { void loadMore(); }}>
                {loadingMore ? '加载中' : '加载更多'}
              </Button>
            </div>
          ) : null}
        </div>
      </div>
    </>
  );
};
