import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, createEvent, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { ArticleContent } from '@/components/reader/ArticleContent';
import type { ItemNote } from '@/api/types';
import { useSettingsStore } from '@/stores/settingsStore';

afterEach(() => {
  vi.restoreAllMocks();
});

const annotatedNote: ItemNote = {
  id: 9,
  item_id: 1,
  quote: '这是一段被引用的正文内容。',
  note: '我的想法',
  color: 'green',
  created_at: '2026-11-28T10:00:00Z',
  updated_at: '2026-11-28T10:00:00Z',
};

describe('ArticleContent', () => {
  it('sanitizes dangerous markup and hardens external links', async () => {
    const { container } = render(
      <ArticleContent html={'<p onclick="steal()">正文<script>alert(1)</script></p><p><a href="https://example.com/post">原文</a></p>'} />,
    );

    expect(container.querySelector('script')).toBeNull();
    expect(container.querySelector('p')?.getAttribute('onclick')).toBeNull();
    await waitFor(() => {
      const anchor = container.querySelector('a');
      expect(anchor).toHaveAttribute('rel', 'noopener noreferrer');
      expect(anchor).toHaveAttribute('target', '_blank');
    });
  });

  it('drops the referrer on article images so WeChat CDNs do not return the hotlink placeholder', () => {
    const { container } = render(
      <ArticleContent html={'<p><img src="https://mmbiz.qpic.cn/sz_mmbiz_jpg/example/640?wx_fmt=jpeg" alt="微信图" /></p>'} />,
    );
    expect(container.querySelector('img')).toHaveAttribute('referrerpolicy', 'no-referrer');
  });

  it('keeps semantic article markup for the stylesheet', () => {
    const { container } = render(
      <ArticleContent html={'<article><h2>标题</h2><p>正文</p><blockquote><p>引用</p></blockquote><figure><img src="/media/x/1" alt="图" /><figcaption>说明</figcaption></figure></article>'} />,
    );
    expect(container.querySelector('.article-body article h2')).toBeInTheDocument();
    expect(container.querySelector('figure figcaption')).toHaveTextContent('说明');
    expect(container.querySelector('img')).toHaveAttribute('alt', '图');
  });
});

describe('ArticleContent image preview', () => {
  const html = [
    '<p><img src="/media/token/one" alt="第一张" /></p>',
    '<p><a href="https://pbs.twimg.com/media/two.jpg?format=jpg&amp;name=large"><img src="/media/token/two" alt="第二张" /></a></p>',
  ].join('');

  it('opens an in-app preview and switches between article images', async () => {
    const { container, getByRole, queryByRole } = render(<ArticleContent html={html} />);
    const images = container.querySelectorAll('img');

    fireEvent.click(images[0]);

    const dialog = getByRole('dialog', { name: '图片预览' });
    expect(dialog.querySelector('.image-preview-count')).toHaveTextContent('1 / 2');
    expect(dialog.querySelector('.image-preview-image')).toHaveAttribute('src', expect.stringContaining('/media/token/one'));

    fireEvent.click(getByRole('button', { name: '下一张' }));
    expect(dialog.querySelector('.image-preview-count')).toHaveTextContent('2 / 2');
    expect(dialog.querySelector('.image-preview-image')).toHaveAttribute('src', expect.stringContaining('/media/token/two'));

    fireEvent.keyDown(window, { key: 'ArrowLeft' });
    expect(dialog.querySelector('.image-preview-count')).toHaveTextContent('1 / 2');

    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() => expect(queryByRole('dialog', { name: '图片预览' })).toBeNull());
  });

  it('previews images wrapped in links instead of opening a new window', async () => {
    const { container } = render(<ArticleContent html={html} />);
    const anchor = container.querySelectorAll('a')[0];
    const image = anchor.querySelector('img')!;
    await waitFor(() => expect(anchor).not.toHaveAttribute('target'));

    const click = createEvent.click(image);
    const notPrevented = fireEvent(image, click);

    expect(click.defaultPrevented).toBe(true);
    expect(notPrevented).toBe(false);
    await waitFor(() => {
      expect(container.ownerDocument.querySelector('[role="dialog"][aria-label="图片预览"]')).toBeInTheDocument();
    });
  });

  it('supports zoom in, zoom out and reset', () => {
    const { container, getByRole } = render(<ArticleContent html={html} />);
    fireEvent.click(container.querySelector('img')!);
    const dialog = getByRole('dialog', { name: '图片预览' });
    const zoomLabel = () => dialog.querySelector('.image-preview-zoom');

    expect(zoomLabel()).toHaveTextContent('100%');
    fireEvent.click(getByRole('button', { name: '放大' }));
    expect(zoomLabel()).toHaveTextContent('125%');
    fireEvent.click(getByRole('button', { name: '缩小' }));
    fireEvent.click(getByRole('button', { name: '缩小' }));
    expect(zoomLabel()).toHaveTextContent('80%');
    fireEvent.click(getByRole('button', { name: '重置缩放' }));
    expect(zoomLabel()).toHaveTextContent('100%');
  });
});

describe('ArticleContent email images', () => {
  it('blocks remote email images until the reader allows them', () => {
    const html = '<p><img src="/media/token/hash" data-remote-src="https://cdn.example.com/logo.png" width="120" height="40" alt="logo" /></p>';
    const onAllowImages = vi.fn();
    const { container, getByRole } = render(
      <ArticleContent html={html} isEmail senderEmail="news@example.com" onAllowImages={onAllowImages} />,
    );

    expect(container.querySelector('.email-image-consent')).toHaveTextContent('1 张远程图片已拦截');
    expect(container.querySelector('img')).toBeNull();
    expect(container.querySelector('.email-image-blocked')).toBeInTheDocument();

    fireEvent.click(getByRole('button', { name: '显示图片' }));

    const image = container.querySelector('img');
    // Proxy-first: the proxied src stays as-is; the original URL is only used
    // if the proxy request fails.
    expect(image).toHaveAttribute('src', '/media/token/hash');
    expect(image).toHaveAttribute('data-remote-src', 'https://cdn.example.com/logo.png');
    expect(container.querySelector('.email-image-consent')).toBeNull();
    expect(onAllowImages).toHaveBeenCalledTimes(1);

    fireEvent.error(image!);
    expect(image).toHaveAttribute('src', 'https://cdn.example.com/logo.png');
  });

  it('keeps rich email markup such as inline styles, data images and backgrounds', () => {
    const html = [
      '<table background="https://cdn.example.com/bg.png" style="background-image:url(\'https://cdn.example.com/bg2.png\')">',
      '<tr><td><center><font color="#336699">标题</font></center>',
      '<img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2n4sAAAAASUVORK5CYII=" data-inline-image="1">',
      '</td></tr></table>',
    ].join('');
    const { container } = render(<ArticleContent html={html} isEmail imagesAllowed />);

    const table = container.querySelector('table');
    expect(table).toHaveAttribute('background', 'https://cdn.example.com/bg.png');
    expect(table?.getAttribute('style')).toContain('background-image');
    expect(container.querySelector('center font')).toHaveTextContent('标题');
    expect(container.querySelector('center font')).toHaveAttribute('color', '#336699');
    expect(container.querySelector('img')?.getAttribute('src')).toContain('data:image/png;base64,');
  });

  it('blocks CSS background images until the reader allows them', () => {
    const html = `<table background="https://cdn.example.com/bg.png" style="background-image:url('https://cdn.example.com/bg2.png');color:red"><tr><td>正文</td></tr></table>`;
    const { container, getByRole } = render(<ArticleContent html={html} isEmail senderEmail="news@example.com" />);

    const table = container.querySelector('table');
    expect(container.querySelector('.email-image-consent')).toHaveTextContent('2 张远程图片已拦截');
    expect(table).not.toHaveAttribute('background');
    expect(table?.getAttribute('style')).not.toContain('background-image');
    expect(table?.getAttribute('style')).toContain('color:red');

    fireEvent.click(getByRole('button', { name: '显示图片' }));
    expect(container.querySelector('table')).toHaveAttribute('background', 'https://cdn.example.com/bg.png');
    expect(container.querySelector('table')?.getAttribute('style')).toContain('background-image');
  });

  it('keeps showing images for an email that was already allowed', () => {
    const html = '<p><img src="/media/token/hash" data-remote-src="https://cdn.example.com/logo.png" alt="logo" /></p>';
    const { container } = render(
      <ArticleContent html={html} isEmail senderEmail="news@example.com" imagesAllowed />,
    );

    expect(container.querySelector('.email-image-consent')).toBeNull();
    expect(container.querySelector('img')).toHaveAttribute('src', '/media/token/hash');
  });

  it('offers to trust the sender and keeps inline images visible', () => {
    const update = vi.fn();
    useSettingsStore.setState((state) => ({ settings: { ...state.settings, email: { ...state.settings.email, block_remote_images: true, trusted_senders: [] } }, update }));
    const html = '<p><img src="/media/token/inline" data-remote-src="https://rill-email-inline.invalid/a/b" data-inline-image="1" alt="inline" /><img src="/media/token/hash" data-remote-src="https://cdn.example.com/logo.png" alt="logo" /></p>';
    const { container, getByRole } = render(
      <ArticleContent html={html} isEmail senderEmail="News@Example.com" />,
    );

    expect(container.querySelector('img')).toHaveAttribute('src', '/media/token/inline');
    fireEvent.click(getByRole('button', { name: '始终显示此发件人的图片' }));
    expect(update).toHaveBeenCalledWith({ email: { trusted_senders: ['news@example.com'] } });
  });
});

describe('ArticleContent annotations', () => {
  it('highlights the excerpt and opens the note from the annotation icon', async () => {
    const { container } = render(
      <ArticleContent
        itemId={1}
        html={`<p>${annotatedNote.quote}</p>`}
        highlights={[annotatedNote]}
      />,
    );

    await waitFor(() => {
      expect(container.querySelector('mark.reader-highlight')).toHaveTextContent(annotatedNote.quote);
    });
    const marks = [...container.querySelectorAll('mark.reader-highlight')];
    expect(marks.map((mark) => mark.textContent).join('')).toBe(annotatedNote.quote);
    const button = container.querySelector('.reader-annotation-btn');
    expect(button).toHaveAttribute('aria-label', '查看笔记');

    fireEvent.click(button!);
    const dialog = await screen.findByRole('dialog', { name: '笔记' });
    expect(within(dialog).getByText(annotatedNote.note)).toBeTruthy();
    expect(within(dialog).getByText(annotatedNote.quote)).toBeTruthy();
  });

  it('highlights a quote that spans bold text and multiple text nodes', async () => {
    const note: ItemNote = {
      ...annotatedNote,
      quote: '开头 加粗文字 结尾',
    };
    const { container } = render(
      <ArticleContent
        itemId={1}
        html={'<p>开头 <strong>加粗文字</strong> 结尾</p>'}
        highlights={[note]}
      />,
    );

    await waitFor(() => {
      expect(container.querySelectorAll('mark.reader-highlight').length).toBe(3);
    });
    const marks = [...container.querySelectorAll('mark.reader-highlight')];
    expect(marks.map((mark) => mark.textContent).join('')).toBe(note.quote);
    expect(container.querySelector('.reader-annotation-btn')).toBeTruthy();
  });

  it('highlights the selected span, not the text immediately after it', async () => {
    const note: ItemNote = { ...annotatedNote, quote: '编程订阅套餐' };
    const { container } = render(
      <ArticleContent
        itemId={1}
        html={'<p>国产 AI 的各种编程订阅套餐一律跳过不买。</p>'}
        highlights={[note]}
      />,
    );

    await waitFor(() => {
      expect(container.querySelector('mark.reader-highlight')).toBeTruthy();
    });
    const mark = container.querySelector('mark.reader-highlight');
    expect(mark).toHaveTextContent('编程订阅套餐');
    expect(mark?.textContent).not.toContain('一律');
  });

  it('shows a selection action and opens the editor with the selected quote', async () => {
    const { container } = render(
      <ArticleContent itemId={1} html={'<p>选中这一段来记笔记。</p>'} />,
    );
    const textNode = container.querySelector('p')?.firstChild;
    expect(textNode).toBeTruthy();
    const range = {
      getBoundingClientRect: () => ({ bottom: 120, left: 80, width: 120 }),
    };
    const selection = {
      isCollapsed: false,
      anchorNode: textNode,
      focusNode: textNode,
      toString: () => '选中这一段来记笔记。',
      getRangeAt: () => range,
    };
    vi.spyOn(window, 'getSelection').mockReturnValue(selection as unknown as Selection);

    act(() => {
      document.dispatchEvent(new Event('selectionchange'));
    });

    const action = await screen.findByRole('button', { name: '记笔记' });
    fireEvent.mouseDown(action);
    fireEvent.click(action);

    const dialog = await screen.findByRole('dialog', { name: '添加笔记' });
    expect(within(dialog).getByLabelText('摘录')).toHaveValue('选中这一段来记笔记。');
  });
});
