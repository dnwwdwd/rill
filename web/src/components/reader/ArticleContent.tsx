import { useEffect, useMemo, useRef, useState } from 'react';
import type { MouseEvent as ReactMouseEvent } from 'react';
import { createPortal } from 'react-dom';
import type { ItemNote } from '@/api/types';
import { ImagePreview, type PreviewImage } from '@/components/reader/ImagePreview';
import { NoteEditorPopover, NoteViewPopover, type NoteAnchor } from '@/components/reader/NotePopover';
import { Icon } from '@/components/ui';
import { useArticleQuote } from '@/hooks/useArticleQuote';
import { sanitizeArticleHtml } from '@/utils/sanitize';
import { cx } from '@/utils/cx';
import { useReaderStore } from '@/stores/readerStore';
import { useSettingsStore } from '@/stores/settingsStore';

interface ArticleContentProps {
  html: string;
  className?: string;
  /** 当前条目 ID；提供时启用正文内选中记笔记与笔记图标。 */
  itemId?: number;
  highlights?: ItemNote[];
  /** 邮件正文使用更紧凑的布局，并启用远程图片放行。 */
  isEmail?: boolean;
  senderEmail?: string | null;
  /** 该邮件条目已选择「显示图片」，之后打开不再拦截。 */
  imagesAllowed?: boolean;
  onAllowImages?: () => void;
}

const isRemoteImageURL = (value: string): boolean => /^(?:https?:)?\/\//i.test(value.trim());

const IMAGE_HREF_PATTERN = /\.(?:avif|bmp|gif|jpe?g|png|svg|webp)(?:[?#].*)?$/i;
const IMAGE_FORMAT_PATTERN = /[?&]format=(?:avif|gif|jpe?g|png|webp)\b/i;

/** 图片链接（例如 X 的 pbs.twimg.com 链接）走预览，不再打开新窗口。 */
const isImageHref = (href: string): boolean => {
  const value = href.trim();
  if (!value) return false;
  return IMAGE_HREF_PATTERN.test(value) || IMAGE_FORMAT_PATTERN.test(value);
};

const imageSource = (image: HTMLImageElement): string =>
  image.currentSrc || image.src || image.getAttribute('src') || image.getAttribute('data-remote-src') || '';

const resolveHref = (href: string): string => {
  try {
    return new URL(href, window.location.href).href;
  } catch {
    return href;
  }
};

/** 追踪像素不该出现在预览里。 */
const isTrackingPixel = (image: HTMLImageElement): boolean =>
  image.naturalWidth > 0 && image.naturalHeight > 0 && image.naturalWidth <= 2 && image.naturalHeight <= 2;

const collectPreviewImages = (root: HTMLElement, active?: HTMLImageElement) => {
  const images: PreviewImage[] = [];
  let index = 0;
  root.querySelectorAll<HTMLImageElement>('img').forEach((image) => {
    if (image.closest('.email-image-blocked') || isTrackingPixel(image)) return;
    const src = imageSource(image);
    if (!src) return;
    if (active && image === active) index = images.length;
    images.push({ src, alt: image.getAttribute('alt') ?? '' });
  });
  return { images, index };
};

const styleHasRemoteBackground = (style: string): boolean =>
  /background(?:-image)?\s*:[^;]*url\(\s*['"]?(?:https?:)?\/\//i.test(style);

const stripRemoteBackgrounds = (root: ParentNode) => {
  root.querySelectorAll('[background]').forEach((element) => {
    if (isRemoteImageURL(element.getAttribute('background') ?? '')) element.removeAttribute('background');
  });
  root.querySelectorAll('[style]').forEach((element) => {
    const style = element.getAttribute('style') ?? '';
    if (!styleHasRemoteBackground(style)) return;
    const cleaned = style
      .split(';')
      .filter((declaration) => !(
        /^\s*background(?:-image)?\s*:/i.test(declaration) &&
        /url\(\s*['"]?(?:https?:)?\/\//i.test(declaration)
      ))
      .join(';');
    if (cleaned.trim()) element.setAttribute('style', cleaned);
    else element.removeAttribute('style');
  });
};

const countRemoteEmailImages = (html: string): number => {
  if (!html.includes('data-remote-src') && !html.includes('background')) return 0;
  const doc = new DOMParser().parseFromString(html, 'text/html');
  let count = 0;
  doc.querySelectorAll('img[data-remote-src]').forEach((image) => {
    if (!image.hasAttribute('data-inline-image')) count += 1;
  });
  doc.querySelectorAll('[background]').forEach((element) => {
    if (isRemoteImageURL(element.getAttribute('background') ?? '')) count += 1;
  });
  doc.querySelectorAll('[style]').forEach((element) => {
    if (styleHasRemoteBackground(element.getAttribute('style') ?? '')) count += 1;
  });
  return count;
};

const emailImagePolicy = (html: string, showRemote: boolean): string => {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  doc.querySelectorAll('img[data-remote-src]').forEach((image) => {
    if (image.hasAttribute('data-inline-image')) return;
    const remote = image.getAttribute('data-remote-src') ?? '';
    if (!remote) return;
    if (showRemote) {
      // Prefer the /media proxy: it avoids mixed-content blocking and works
      // for hosts that reject browser Referer headers. The original URL stays
      // on the tag as a fallback when the proxy fails.
      if (!image.getAttribute('src')) image.setAttribute('src', remote);
      image.setAttribute('referrerpolicy', 'no-referrer');
      return;
    }
    const width = Number(image.getAttribute('width') ?? '0');
    const height = Number(image.getAttribute('height') ?? '0');
    // 追踪像素不值得占位。
    if ((width > 0 && width <= 2) || (height > 0 && height <= 2)) {
      image.remove();
      return;
    }
    const placeholder = doc.createElement('span');
    placeholder.className = 'email-image-blocked';
    placeholder.setAttribute('role', 'img');
    placeholder.setAttribute('aria-label', '远程图片已拦截');
    if (width > 0) placeholder.setAttribute('width', String(Math.min(width, 640)));
    if (height > 0) placeholder.setAttribute('height', String(Math.min(height, 480)));
    image.replaceWith(placeholder);
  });
  if (!showRemote) stripRemoteBackgrounds(doc);
  return doc.body.innerHTML;
};

const ANNOTATION_ICON = [
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"',
  ' stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">',
  '<path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7',
  ' 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8',
  ' 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z"/>',
  '</svg>',
].join('');

const unwrapHighlights = (root: HTMLElement) => {
  root.querySelectorAll('.reader-annotation-btn').forEach((button) => button.remove());
  root.querySelectorAll('mark[data-rill-highlight]').forEach((mark) => {
    const parent = mark.parentNode;
    if (!parent) return;
    while (mark.firstChild) parent.insertBefore(mark.firstChild, mark);
    parent.removeChild(mark);
    parent.normalize();
  });
};

interface TextSegment {
  node: Text;
  start: number;
  end: number;
}

/**
 * 把正文文本和节点位置建立映射。块级元素之间补一个空格，使跨段落选区
 * 与浏览器 selection.toString() 的空白形态尽量一致。
 */
const collectTextMap = (root: HTMLElement): { text: string; segments: TextSegment[] } => {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let node = walker.nextNode() as Text | null;
  let text = '';
  let lastBlock: Element | null = null;
  const segments: TextSegment[] = [];
  while (node) {
    if (node.parentElement?.closest('mark[data-rill-highlight], .reader-annotation-btn')) {
      node = walker.nextNode() as Text | null;
      continue;
    }
    const value = node.textContent ?? '';
    if (value) {
      const block = node.parentElement?.closest('p,li,blockquote,h1,h2,h3,h4,pre,td,th,article,section,div') ?? root;
      if (lastBlock && block !== lastBlock) text += ' ';
      const start = text.length;
      text += value;
      segments.push({ node, start, end: text.length });
      lastBlock = block;
    }
    node = walker.nextNode() as Text | null;
  }
  return { text, segments };
};

const normalizeText = (input: string) => {
  let out = '';
  const map: number[] = [];
  let inSpace = false;
  for (let index = 0; index < input.length; index += 1) {
    const char = input[index];
    if (/\s/.test(char)) {
      if (!inSpace) {
        out += ' ';
        map.push(index);
        inSpace = true;
      }
    } else {
      out += char;
      map.push(index);
      inSpace = false;
    }
  }
  return { out, map };
};

const applyHighlights = (root: HTMLElement, highlights: ItemNote[]) => {
  unwrapHighlights(root);
  for (const highlight of highlights) {
    const quote = highlight.quote.replace(/\s+/g, ' ').trim();
    if (quote.length < 2) continue;
    const { text, segments } = collectTextMap(root);
    const { out, map } = normalizeText(text);
    const at = out.indexOf(quote);
    if (at < 0) continue;
    const start = map[at];
    const after = at + quote.length;
    const end = after < map.length ? map[after] : text.length;
    const marks: HTMLElement[] = [];
    for (const segment of segments) {
      if (segment.end <= start || segment.start >= end) continue;
      const localStart = Math.max(start, segment.start) - segment.start;
      const localEnd = Math.min(end, segment.end) - segment.start;
      if (localEnd <= localStart) continue;
      let target: Text = segment.node;
      if (localStart > 0) target = target.splitText(localStart);
      // 第二次 splitText 的返回值是选区之后的部分；这里要保留并包裹前一段，
      // 不能再把 target 指向返回值，否则高亮会落到选区后面同样长度的文字上。
      if (localEnd - localStart < target.length) target.splitText(localEnd - localStart);
      const parent = target.parentNode;
      if (!parent) continue;
      const mark = document.createElement('mark');
      mark.className = `reader-highlight is-${highlight.color || 'yellow'}`;
      mark.dataset.rillHighlight = 'true';
      parent.insertBefore(mark, target);
      mark.appendChild(target);
      marks.push(mark);
    }
    if (marks.length > 0 && highlight.id > 0) {
      const last = marks[marks.length - 1];
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'reader-annotation-btn';
      button.dataset.noteId = String(highlight.id);
      button.title = '查看笔记';
      button.setAttribute('aria-label', '查看笔记');
      button.innerHTML = ANNOTATION_ICON;
      last.parentNode?.insertBefore(button, last.nextSibling);
    }
  }
};

export const ArticleContent = ({ html, className, itemId, highlights = [], isEmail = false, senderEmail, imagesAllowed = false, onAllowImages }: ArticleContentProps) => {
  const ref = useRef<HTMLDivElement>(null);
  const blockRemoteImages = useSettingsStore((state) => state.settings.email.block_remote_images);
  const trustedSenders = useSettingsStore((state) => state.settings.email.trusted_senders);
  const createNote = useReaderStore((state) => state.createNote);
  const updateNote = useReaderStore((state) => state.updateNote);
  const deleteNote = useReaderStore((state) => state.deleteNote);
  const [allowOnce, setAllowOnce] = useState(false);
  const [preview, setPreview] = useState<{ images: PreviewImage[]; index: number } | null>(null);
  const [viewNote, setViewNote] = useState<{ note: ItemNote; anchor: NoteAnchor } | null>(null);
  const [editor, setEditor] = useState<{ note?: ItemNote; quote: string; anchor: NoteAnchor } | null>(null);
  const { selectionAction, dismissSelectionAction } = useArticleQuote(ref, { trackAction: Boolean(itemId) });
  const sanitized = useMemo(() => sanitizeArticleHtml(html, { email: isEmail }), [html, isEmail]);
  const sender = (senderEmail ?? '').trim().toLowerCase();
  const trusted = Boolean(sender) && trustedSenders.includes(sender);
  const showRemote = !isEmail || !blockRemoteImages || trusted || imagesAllowed || allowOnce;
  const remoteCount = useMemo(
    () => (isEmail ? countRemoteEmailImages(sanitized) : 0),
    [isEmail, sanitized],
  );
  const content = useMemo(
    () => (isEmail ? emailImagePolicy(sanitized, showRemote) : sanitized),
    [isEmail, sanitized, showRemote],
  );

  useEffect(() => {
    const root = ref.current;
    if (!root) return;
    root.querySelectorAll('a').forEach((anchor) => {
      anchor.setAttribute('rel', 'noopener noreferrer');
      anchor.setAttribute('target', '_blank');
      // 图片链接改为应用内预览；保留 href 供右键/无脚本场景使用。
      if (anchor.querySelector('img') && isImageHref(anchor.getAttribute('href') ?? '')) {
        anchor.setAttribute('data-rill-image-link', 'true');
        anchor.removeAttribute('target');
      }
    });
    root.querySelectorAll<HTMLImageElement>('img[data-remote-src]').forEach((image) => {
      if (image.hasAttribute('data-inline-image')) return;
      const remote = image.getAttribute('data-remote-src');
      if (!remote) return;
      const fallback = () => {
        if (image.getAttribute('src') !== remote) image.setAttribute('src', remote);
      };
      image.addEventListener('error', fallback, { once: true });
      if (image.complete && image.naturalWidth === 0 && (image.getAttribute('src') ?? '').startsWith('/media/')) {
        fallback();
      }
    });
    applyHighlights(root, highlights);
  }, [content, highlights]);

  useEffect(() => {
    setAllowOnce(false);
    setPreview(null);
  }, [html]);

  const openPreview = (image: HTMLImageElement) => {
    const root = ref.current;
    if (!root) return;
    const { images, index } = collectPreviewImages(root, image);
    if (images.length > 0) setPreview({ images, index });
  };

  const openPreviewFromLink = (href: string) => {
    const root = ref.current;
    if (!root) return;
    const src = resolveHref(href);
    const { images } = collectPreviewImages(root);
    const existing = images.findIndex((image) => image.src === src);
    if (existing >= 0) {
      setPreview({ images, index: existing });
      return;
    }
    setPreview({ images: [...images, { src, alt: '' }], index: images.length });
  };

  const handleContentClick = (event: ReactMouseEvent<HTMLDivElement>) => {
    const root = ref.current;
    if (!root) return;
    const target = event.target;
    if (!(target instanceof Element)) return;
    const annotation = target.closest<HTMLElement>('[data-note-id]');
    if (annotation && root.contains(annotation)) {
      const noteId = Number(annotation.dataset.noteId);
      const note = highlights.find((entry) => entry.id === noteId);
      if (note) {
        event.preventDefault();
        event.stopPropagation();
        const rect = annotation.getBoundingClientRect();
        setViewNote({
          note,
          anchor: {
            top: Math.min(window.innerHeight - 48, rect.bottom + 8),
            left: Math.min(Math.max(rect.left + rect.width / 2, 64), window.innerWidth - 64),
          },
        });
        return;
      }
    }
    const image = target.closest('img');
    if (image && root.contains(image)) {
      event.preventDefault();
      openPreview(image as HTMLImageElement);
      return;
    }
    const anchor = target.closest('a');
    if (!anchor || !root.contains(anchor)) return;
    const href = anchor.getAttribute('href') ?? '';
    if (!isImageHref(href)) return;
    event.preventDefault();
    openPreviewFromLink(href);
  };

  const allowSender = () => {
    if (!sender) return;
    useSettingsStore.getState().update({
      email: { trusted_senders: Array.from(new Set([...trustedSenders, sender])) },
    });
  };

  const allowImages = () => {
    setAllowOnce(true);
    onAllowImages?.();
  };

  const liveViewNote = viewNote
    ? highlights.find((entry) => entry.id === viewNote.note.id) ?? viewNote.note
    : null;

  const saveEditor = async (input: { quote: string; note: string; color: ItemNote['color'] }) => {
    if (!itemId || !editor) return;
    if (editor.note) {
      const updated = await updateNote(itemId, editor.note.id, input);
      if (updated) setEditor(null);
      return;
    }
    const created = await createNote(itemId, input);
    if (created) setEditor(null);
  };

  const deleteEditingNote = async () => {
    if (!itemId || !editor?.note) return;
    await deleteNote(itemId, editor.note.id);
    setEditor(null);
  };

  const deleteViewedNote = async () => {
    if (!itemId || !viewNote) return;
    await deleteNote(itemId, viewNote.note.id);
    setViewNote(null);
  };

  return (
    <>
      {isEmail && remoteCount > 0 && !showRemote ? (
        <div className="email-image-consent">
          <span>{remoteCount} 张远程图片已拦截</span>
          <button type="button" onClick={allowImages}>显示图片</button>
          {sender ? (
            <button type="button" className="email-image-consent-link" onClick={allowSender}>
              始终显示此发件人的图片
            </button>
          ) : null}
        </div>
      ) : null}
      <div
        ref={ref}
        className={cx('article-body', isEmail && 'is-email', className)}
        onClick={handleContentClick}
        dangerouslySetInnerHTML={{ __html: content }}
      />
      {preview ? (
        <ImagePreview images={preview.images} initialIndex={preview.index} onClose={() => setPreview(null)} />
      ) : null}
      {itemId && selectionAction ? createPortal(
        <button
          type="button"
          className="note-selection-action"
          style={{ top: selectionAction.top, left: selectionAction.left }}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => {
            window.getSelection()?.removeAllRanges?.();
            setEditor({
              quote: selectionAction.text,
              anchor: { top: selectionAction.top, left: selectionAction.left },
            });
            dismissSelectionAction();
          }}
        >
          <Icon name="pencil" size={13} /> 记笔记
        </button>,
        document.body,
      ) : null}
      {viewNote && liveViewNote ? (
        <NoteViewPopover
          note={liveViewNote}
          anchor={viewNote.anchor}
          onClose={() => setViewNote(null)}
          onEdit={() => {
            setEditor({ note: liveViewNote, quote: liveViewNote.quote, anchor: viewNote.anchor });
            setViewNote(null);
          }}
          onDelete={deleteViewedNote}
        />
      ) : null}
      {editor ? (
        <NoteEditorPopover
          note={editor.note}
          quote={editor.quote}
          anchor={editor.anchor}
          onCancel={() => setEditor(null)}
          onSave={saveEditor}
          onDelete={editor.note ? deleteEditingNote : undefined}
        />
      ) : null}
    </>
  );
};
