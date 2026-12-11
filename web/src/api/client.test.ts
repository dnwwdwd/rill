import { afterEach, describe, expect, it, vi } from 'vitest';

describe('httpClient.getItems', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it('serializes the later filter into the request URL', async () => {
    vi.stubEnv('VITE_USE_MOCK', 'false');
    const fetchMock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => new Response(
      JSON.stringify({ items: [], next_cursor: null }),
      { status: 200, headers: { 'Content-Type': 'application/json' } },
    ));
    vi.stubGlobal('fetch', fetchMock);
    const { api } = await import('@/api/client');

    await api.getItems({ later: true, limit: 12 });

    const url = String(fetchMock.mock.calls[0][0]);
    expect(url).toContain('/items?');
    expect(url).toContain('later=1');
    expect(url).not.toContain('unread=1');
    expect(url).not.toContain('starred=1');
  });
});

describe('httpClient.listNotes', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it('serializes note filters into the request URL', async () => {
    vi.stubEnv('VITE_USE_MOCK', 'false');
    const fetchMock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => new Response(
      JSON.stringify({ notes: [], next_cursor: null }),
      { status: 200, headers: { 'Content-Type': 'application/json' } },
    ));
    vi.stubGlobal('fetch', fetchMock);
    const { api } = await import('@/api/client');

    await api.listNotes({ q: '想法', color: 'green', source_id: 7, limit: 30 });

    const url = String(fetchMock.mock.calls[0][0]);
    expect(url).toContain('/notes?');
    expect(url).toContain(`q=${encodeURIComponent('想法')}`);
    expect(url).toContain('color=green');
    expect(url).toContain('source_id=7');
    expect(url).toContain('limit=30');
  });
});
