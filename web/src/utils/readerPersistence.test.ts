import { beforeEach, describe, expect, it } from 'vitest';
import {
  loadViewPosition,
  readerViewKey,
  saveViewPosition,
} from '@/utils/readerPersistence';


describe('readerPersistence view positions', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('derives a stable view key per filter type', () => {
    expect(readerViewKey({ type: 'inbox' })).toBe('inbox');
    expect(readerViewKey({ type: 'starred' })).toBe('starred');
    expect(readerViewKey({ type: 'source', sourceId: 12 })).toBe('source:12');
    expect(readerViewKey({ type: 'folder', folderId: 3 })).toBe('folder:3');
  });

  it('saves and loads a position per view', () => {
    saveViewPosition('source:12', { offset: 480, anchor: 33, anchorDelta: -18, atBottom: true, ts: 1 });
    expect(loadViewPosition('source:12')).toMatchObject({ offset: 480, anchor: 33, anchorDelta: -18, atBottom: true });
    // 另一个视图互不影响
    expect(loadViewPosition('source:13')).toBeNull();
  });

  it('keeps only the most recent views (bounded storage)', () => {
    for (let i = 1; i <= 50; i += 1) {
      saveViewPosition(`source:${i}`, { offset: i, anchor: null, ts: i });
    }
    expect(loadViewPosition('source:50')).toMatchObject({ offset: 50 });
    expect(loadViewPosition('source:1')).toBeNull();
  });

  it('rejects invalid payloads', () => {
    saveViewPosition('inbox', { offset: Number.NaN, anchor: null, ts: 1 });
    expect(loadViewPosition('inbox')).toBeNull();
  });

  it('defaults delta and bottom flags for legacy entries', () => {
    window.localStorage.setItem('rill.reader.viewPos.v1', JSON.stringify({
      'source:99': { offset: 200, anchor: 5, ts: 2 },
    }));
    expect(loadViewPosition('source:99')).toMatchObject({ offset: 200, anchor: 5, anchorDelta: 0, atBottom: false });
  });
});
