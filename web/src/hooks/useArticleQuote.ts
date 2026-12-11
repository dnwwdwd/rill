import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';

const MAX_QUOTE_LENGTH = 4000;

export interface ArticleSelectionAction {
  text: string;
  /** fixed 定位用的视口坐标（选区底部中心）。 */
  top: number;
  left: number;
}

const isInArticleBody = (root: HTMLElement, node: Node | null): boolean => {
  if (!node) return false;
  const element = node.nodeType === Node.ELEMENT_NODE
    ? node as Element
    : node.parentElement;
  const body = element?.closest('.article-body');
  return Boolean(body && root.contains(body));
};

const sameAction = (a: ArticleSelectionAction | null, b: ArticleSelectionAction | null) => {
  if (a === b) return true;
  if (!a || !b) return false;
  return a.text === b.text && Math.abs(a.top - b.top) < 1 && Math.abs(a.left - b.left) < 1;
};

/**
 * 记录正文中的最近一次有效选区。
 *
 * 点击「添加笔记」或顶栏铅笔时，浏览器通常已经把选区收起；只依赖
 * onMouseUp 也会漏掉触摸选择和键盘选择，因此这里同时监听 selectionchange，
 * 把最近一次正文选区保留下来供编辑器回填。
 *
 * trackAction 为 true 时还会暴露选区位置，用于在正文里就地弹出「记笔记」。
 */
export const useArticleQuote = (
  articleRef: RefObject<HTMLElement | null>,
  options: { trackAction?: boolean } = {},
) => {
  const savedRef = useRef('');
  const [selectionAction, setSelectionAction] = useState<ArticleSelectionAction | null>(null);
  const trackAction = Boolean(options.trackAction);

  const readSelection = useCallback((): ArticleSelectionAction | null => {
    const root = articleRef.current;
    if (!root) return null;
    const selection = window.getSelection();
    if (!selection || selection.isCollapsed) return null;
    // 选区起点和终点都必须在正文内，避免把标题、笔记区或侧栏一起框进来。
    // 双语模式存在多个 .article-body，按节点所属容器判断而不是只取第一个。
    if (!isInArticleBody(root, selection.anchorNode)) return null;
    if (!isInArticleBody(root, selection.focusNode)) return null;
    const text = selection.toString().trim().slice(0, MAX_QUOTE_LENGTH);
    if (!text) return null;
    let top = window.innerHeight / 2;
    let left = window.innerWidth / 2;
    try {
      const rect = selection.getRangeAt(0).getBoundingClientRect();
      top = Math.min(window.innerHeight - 48, rect.bottom + 8);
      left = Math.min(Math.max(rect.left + rect.width / 2, 64), window.innerWidth - 64);
    } catch {
      /* 某些触摸选区没有可用的 Range；仍保留文本供笔记回填。 */
    }
    return { text, top, left };
  }, [articleRef]);

  const getSelectedText = useCallback(() => {
    const selected = readSelection();
    if (!selected) return '';
    savedRef.current = selected.text;
    return selected.text;
  }, [readSelection]);

  const getQuote = useCallback(() => getSelectedText() || savedRef.current, [getSelectedText]);

  const dismissSelectionAction = useCallback(() => {
    setSelectionAction(null);
  }, []);

  const clearQuote = useCallback(() => {
    savedRef.current = '';
    setSelectionAction(null);
  }, []);

  useEffect(() => {
    const update = () => {
      const selected = readSelection();
      if (selected) savedRef.current = selected.text;
      if (!trackAction) return;
      setSelectionAction((current) => (sameAction(current, selected) ? current : selected));
    };
    const hide = () => {
      if (trackAction) setSelectionAction(null);
    };
    document.addEventListener('selectionchange', update);
    window.addEventListener('scroll', hide, true);
    return () => {
      document.removeEventListener('selectionchange', update);
      window.removeEventListener('scroll', hide, true);
    };
  }, [readSelection, trackAction]);

  return { getQuote, getSelectedText, clearQuote, selectionAction, dismissSelectionAction };
};
