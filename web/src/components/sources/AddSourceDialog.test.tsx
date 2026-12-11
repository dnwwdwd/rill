import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { mockApi } from '@/api/mock/mockApi';
import { createSeedData } from '@/api/mock/seed';
import { AddSourceDialog, bskyHandleFromInput, bskyRssUrl, xHandleFromInput } from '@/components/sources/AddSourceDialog';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';

const seedSource = createSeedData().sources[0];

describe('xHandleFromInput', () => {
  it('recognizes X profile links and handles', () => {
    expect(xHandleFromInput('@example_user')).toBe('example_user');
    expect(xHandleFromInput('example_user')).toBe('example_user');
    expect(xHandleFromInput('https://x.com/example_user')).toBe('example_user');
    expect(xHandleFromInput('x.com/example_user/status/123')).toBe('example_user');
    expect(xHandleFromInput('https://mobile.twitter.com/example_user/')).toBe('example_user');
  });

  it('leaves normal feed and site URLs to discovery', () => {
    expect(xHandleFromInput('https://example.com/feed.xml')).toBeNull();
    expect(xHandleFromInput('example.com')).toBeNull();
    expect(xHandleFromInput('@bad-handle!')).toBeNull();
    expect(xHandleFromInput('2803301701')).toBeNull();
    expect(xHandleFromInput('5ed33dcc418a84a046f579ec')).toBeNull();
    expect(xHandleFromInput('bestblogs:OpenAI')).toBeNull();
    expect(xHandleFromInput('')).toBeNull();
  });
});

describe('bskyHandleFromInput', () => {
  it('recognizes Bluesky profile links and dotted handles', () => {
    expect(bskyHandleFromInput('https://bsky.app/profile/bsky.app')).toBe('bsky.app');
    expect(bskyHandleFromInput('bsky.app/profile/alice.example.com/rss')).toBe('alice.example.com');
    expect(bskyHandleFromInput('@alice.bsky.social')).toBe('alice.bsky.social');
    expect(bskyHandleFromInput('https://bsky.app/profile/alice.test/profile-dialog')).toBe('alice.test');
  });

  it('rejects non-Bluesky input', () => {
    expect(bskyHandleFromInput('example_user')).toBeNull();
    expect(bskyHandleFromInput('@twitter-style')).toBeNull();
    expect(bskyHandleFromInput('https://example.com/profile/alice')).toBeNull();
    expect(bskyHandleFromInput('bestblogs:OpenAI')).toBeNull();
    expect(bskyHandleFromInput('')).toBeNull();
  });

  it('builds the official RSS url', () => {
    expect(bskyRssUrl('alice.bsky.social')).toBe('https://bsky.app/profile/alice.bsky.social/rss');
  });
});

afterEach(() => {
  act(() => {
    useSourcesStore.setState({ folders: [], sources: [], loaded: false, health: {} });
  });
});

describe('creator search mode', () => {
  it('searches and batch subscribes selected candidates', async () => {
    await mockApi.signIn?.();
    useSourcesStore.setState({ folders: [], sources: [], loaded: true });
    const onClose = vi.fn();
    render(<AddSourceDialog open onClose={onClose} />);

    fireEvent.click(screen.getByRole('button', { name: '搜索创作者' }));
    fireEvent.change(screen.getByLabelText('创作者名称'), { target: { value: '这集我看过' } });
    fireEvent.click(screen.getByRole('button', { name: '搜索' }));

    const candidates = await screen.findAllByRole('button', { name: /这集我看过/ });
    expect(candidates.length).toBeGreaterThan(0);
    fireEvent.click(candidates[0]);
    const subscribe = screen.getByRole('button', { name: '订阅选中 (1)' });
    expect(subscribe).toBeEnabled();
    fireEvent.click(subscribe);

    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it('uses platform defaults unless the user picks a refresh interval', async () => {
    await mockApi.signIn?.();
    useSourcesStore.setState({ folders: [], sources: [], loaded: true });
    const onClose = vi.fn();
    const createSources = vi.spyOn(mockApi, 'createSources');
    render(<AddSourceDialog open onClose={onClose} />);

    fireEvent.click(screen.getByRole('button', { name: '搜索创作者' }));
    const refresh = screen.getByLabelText('刷新间隔') as HTMLSelectElement;
    expect(refresh.value).toBe('default');
    fireEvent.change(refresh, { target: { value: '3600' } });

    fireEvent.change(screen.getByLabelText('创作者名称'), { target: { value: 'OpenAI' } });
    fireEvent.click(screen.getByRole('button', { name: '搜索' }));
    const candidates = await screen.findAllByRole('button', { name: /OpenAI/ });
    fireEvent.click(candidates[0]);
    fireEvent.click(screen.getByRole('button', { name: '订阅选中 (1)' }));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(createSources).toHaveBeenCalledWith(expect.arrayContaining([
      expect.objectContaining({ refresh_seconds: 3600 }),
    ]));
  });
});

describe('link mode options', () => {
  const openDialog = async () => {
    await mockApi.signIn?.();
    useSourcesStore.setState({ folders: [], sources: [], loaded: true });
    const onClose = vi.fn();
    render(<AddSourceDialog open onClose={onClose} />);
    return onClose;
  };

  it('passes refresh interval and advanced options through', async () => {
    const onClose = await openDialog();
    const createSource = vi.spyOn(mockApi, 'createSource');

    fireEvent.change(screen.getByLabelText('订阅源地址或社交账号'), {
      target: { value: 'https://example.com/feed.xml' },
    });
    fireEvent.change(screen.getByLabelText('刷新间隔'), { target: { value: '7200' } });
    fireEvent.click(screen.getByRole('button', { name: '更多选项' }));
    fireEvent.change(screen.getByLabelText('自定义名称'), { target: { value: '自定义源' } });
    fireEvent.click(screen.getByRole('switch', { name: '抓取全文' }));
    fireEvent.change(screen.getByLabelText('保留天数'), { target: { value: '30' } });
    fireEvent.change(screen.getByLabelText('最多保留条数'), { target: { value: '500' } });
    fireEvent.change(screen.getByLabelText('备用源地址'), { target: { value: 'https://example.com/backup.xml' } });
    fireEvent.click(screen.getByRole('button', { name: '添加订阅' }));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(createSource).toHaveBeenCalledWith(expect.objectContaining({
      name: '自定义源',
      feed_url: 'https://example.com/feed.xml',
      refresh_seconds: 7200,
      full_text: true,
      retention_days: 30,
      retention_max_items: 500,
      fallback_url: 'https://example.com/backup.xml',
    }));
  });

  it('clamps wechat article links to at least 30 minutes', async () => {
    const onClose = await openDialog();
    // mock 默认需要已连接微信读书；这里只验证透传，直接 stub 解析与创建。
    const settingsState = useSettingsStore.getState();
    act(() => {
      useSettingsStore.setState({
        settings: {
          ...settingsState.settings,
          wechat: { ...settingsState.settings.wechat, enabled: true, weread_connected: true },
        },
      });
    });
    vi.spyOn(mockApi, 'wechatResolveArticle').mockResolvedValue({
      fake_id: 'MzA5MTA0MDAwMTAz',
      name: '测试公众号',
    });
    const createWechat = vi.spyOn(mockApi, 'createWechatSource').mockResolvedValue({
      ...seedSource,
      id: 99,
      kind: 'wechat',
      name: '测试公众号',
    });

    fireEvent.change(screen.getByLabelText('订阅源地址或社交账号'), {
      target: { value: 'https://mp.weixin.qq.com/s/abcdefg' },
    });
    // 公众号链接下 15 分钟选项被隐藏，只能选 ≥ 30 分钟。
    expect(screen.queryByRole('option', { name: '15 分钟' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '添加订阅' }));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(createWechat).toHaveBeenCalledWith(expect.objectContaining({
      account: 'MzA5MTA0MDAwMTAz',
      refresh_seconds: 1800,
    }));
  });
});
