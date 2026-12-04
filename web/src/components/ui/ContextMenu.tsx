import {
  Fragment,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent as ReactMouseEvent,
} from 'react';
import { createPortal } from 'react-dom';
import { Icon, type IconName } from '@/components/ui/Icon';
import { cx } from '@/utils/cx';

export interface ContextMenuItem {
  id: string;
  label: string;
  icon?: IconName;
  danger?: boolean;
  disabled?: boolean;
  /** 传 undefined 时不显示勾选列；true/false 显示勾选状态。 */
  checked?: boolean;
  separator?: boolean;
  indent?: number;
  /** 切换菜单视图时保持打开（如「移动到分组…」/「返回」）。 */
  keepOpen?: boolean;
  /** 桌面端多级子菜单项。 */
  children?: ContextMenuItem[];
  submenuTitle?: string;
  onSelect?: () => void;
}

interface ContextMenuProps {
  x: number;
  y: number;
  items: ContextMenuItem[];
  label: string;
  title?: string;
  onClose: () => void;
}

interface Point {
  x: number;
  y: number;
}

const VIEWPORT_MARGIN = 8;
const SUBMENU_OPEN_DELAY_MS = 150;
const SUBMENU_CLOSE_DELAY_MS = 240;
const SUBMENU_GAP = 4;

const sign = (p1: Point, p2: Point, p3: Point): number =>
  (p1.x - p3.x) * (p2.y - p3.y) - (p2.x - p3.x) * (p1.y - p3.y);

/** 判断点 p 是否位于三角形 (v1, v2, v3) 内（安全三角区）。 */
export const isPointInTriangle = (p: Point, v1: Point, v2: Point, v3: Point): boolean => {
  const d1 = sign(p, v1, v2);
  const d2 = sign(p, v2, v3);
  const d3 = sign(p, v3, v1);
  const hasNeg = d1 < 0 || d2 < 0 || d3 < 0;
  const hasPos = d1 > 0 || d2 > 0 || d3 > 0;
  return !(hasNeg && hasPos);
};

export const ContextMenu = ({ x, y, items, label, title, onClose }: ContextMenuProps) => {
  const menuRef = useRef<HTMLDivElement>(null);
  const submenuRef = useRef<HTMLDivElement>(null);
  const closeRef = useRef(onClose);
  closeRef.current = onClose;

  const [openSubmenuId, setOpenSubmenuId] = useState<string | null>(null);
  const [submenuAnchor, setSubmenuAnchor] = useState<{ top: number; bottom: number; left: number; right: number } | null>(null);
  const [submenuPos, setSubmenuPos] = useState<{ left: number; top: number; side: 'right' | 'left' }>({
    left: x,
    top: y,
    side: 'right',
  });

  const openTimerRef = useRef<number | null>(null);
  const closeTimerRef = useRef<number | null>(null);
  const safeAnchorPointRef = useRef<Point | null>(null);
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({});

  const clearTimers = useCallback(() => {
    if (openTimerRef.current !== null) {
      window.clearTimeout(openTimerRef.current);
      openTimerRef.current = null;
    }
    if (closeTimerRef.current !== null) {
      window.clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  }, []);

  useEffect(() => () => clearTimers(), [clearTimers]);

  const activeParentItem = openSubmenuId
    ? items.find((item) => item.id === openSubmenuId && item.children && item.children.length > 0) ?? null
    : null;

  useLayoutEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const rect = menu.getBoundingClientRect();
    const left = Math.max(VIEWPORT_MARGIN, Math.min(x, window.innerWidth - rect.width - VIEWPORT_MARGIN));
    const top = Math.max(VIEWPORT_MARGIN, Math.min(y, window.innerHeight - rect.height - VIEWPORT_MARGIN));
    menu.style.left = `${left}px`;
    menu.style.top = `${top}px`;
  }, [x, y, items]);

  useLayoutEffect(() => {
    const sub = submenuRef.current;
    if (!sub || !submenuAnchor || !activeParentItem) return;
    const rect = sub.getBoundingClientRect();
    const fitsRight = submenuAnchor.right + SUBMENU_GAP + rect.width <= window.innerWidth - VIEWPORT_MARGIN;
    const side: 'right' | 'left' = fitsRight ? 'right' : 'left';
    const rawLeft = side === 'right'
      ? submenuAnchor.right + SUBMENU_GAP
      : submenuAnchor.left - rect.width - SUBMENU_GAP;
    const left = Math.max(VIEWPORT_MARGIN, Math.min(rawLeft, window.innerWidth - rect.width - VIEWPORT_MARGIN));
    const top = Math.max(
      VIEWPORT_MARGIN,
      Math.min(submenuAnchor.top - 4, window.innerHeight - rect.height - VIEWPORT_MARGIN),
    );
    setSubmenuPos({ left, top, side });
  }, [submenuAnchor, activeParentItem]);

  useEffect(() => {
    const menu = menuRef.current;
    menu?.querySelector<HTMLButtonElement>('.tree-menu-item:not(:disabled)')?.focus();
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as Node;
      if (!menuRef.current?.contains(target) && !submenuRef.current?.contains(target)) {
        closeRef.current();
      }
    };
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeRef.current();
      }
    };
    const close = () => closeRef.current();
    const onScroll = (event: Event) => {
      const target = event.target as Node;
      if (!menuRef.current?.contains(target) && !submenuRef.current?.contains(target)) {
        closeRef.current();
      }
    };
    document.addEventListener('mousedown', onPointerDown, true);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', close);
    window.addEventListener('blur', close);
    window.addEventListener('scroll', onScroll, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown, true);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', close);
      window.removeEventListener('blur', close);
      window.removeEventListener('scroll', onScroll, true);
    };
  }, [items.length, title]);

  const openSubmenuImmediate = (item: ContextMenuItem, element?: HTMLButtonElement | null) => {
    clearTimers();
    if (!item.children || item.children.length === 0) {
      setOpenSubmenuId(null);
      setSubmenuAnchor(null);
      return;
    }
    const targetEl = element ?? itemRefs.current[item.id];
    if (targetEl) {
      const rect = targetEl.getBoundingClientRect();
      setSubmenuAnchor({ top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right });
    }
    setOpenSubmenuId(item.id);
  };

  const isInSafeTriangle = (clientX: number, clientY: number): boolean => {
    const sub = submenuRef.current;
    const anchor = safeAnchorPointRef.current;
    if (!sub || !anchor || !activeParentItem) return false;
    const rect = sub.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return false;
    const edgeX = submenuPos.side === 'right' ? rect.left : rect.right;
    return isPointInTriangle(
      { x: clientX, y: clientY },
      anchor,
      { x: edgeX, y: rect.top },
      { x: edgeX, y: rect.bottom },
    );
  };

  const scheduleSwitchOrClose = (hoveredItem: ContextMenuItem, event: ReactMouseEvent<HTMLButtonElement>) => {
    if (openTimerRef.current !== null) {
      window.clearTimeout(openTimerRef.current);
      openTimerRef.current = null;
    }

    if (hoveredItem.id === openSubmenuId && hoveredItem.children?.length) {
      if (closeTimerRef.current !== null) {
        window.clearTimeout(closeTimerRef.current);
        closeTimerRef.current = null;
      }
      safeAnchorPointRef.current = { x: event.clientX, y: event.clientY };
      return;
    }

    const inTriangle = openSubmenuId !== null && isInSafeTriangle(event.clientX, event.clientY);
    const delay = inTriangle ? SUBMENU_CLOSE_DELAY_MS : SUBMENU_CLOSE_DELAY_MS;

    if (inTriangle) {
      // 在安全三角区内：暂缓切换到途经的其他菜单项，保持子菜单 B 打开；
      // 若鼠标停留在途经项超过关闭延时，再执行关闭/切换。
      if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current);
      const targetEl = event.currentTarget;
      closeTimerRef.current = window.setTimeout(() => {
        closeTimerRef.current = null;
        if (hoveredItem.children?.length) {
          openSubmenuImmediate(hoveredItem, targetEl);
        } else {
          setOpenSubmenuId(null);
          setSubmenuAnchor(null);
        }
      }, delay);
      return;
    }

    // 不在安全三角区内：按关闭延时关闭旧子菜单，按开启延时打开新子菜单
    if (openSubmenuId !== null) {
      if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current);
      closeTimerRef.current = window.setTimeout(() => {
        closeTimerRef.current = null;
        setOpenSubmenuId(null);
        setSubmenuAnchor(null);
      }, delay);
    }

    if (hoveredItem.children && hoveredItem.children.length > 0 && !hoveredItem.disabled) {
      const targetEl = event.currentTarget;
      openTimerRef.current = window.setTimeout(() => {
        openTimerRef.current = null;
        safeAnchorPointRef.current = { x: event.clientX, y: event.clientY };
        openSubmenuImmediate(hoveredItem, targetEl);
      }, SUBMENU_OPEN_DELAY_MS);
    }
  };

  const handleParentMouseMove = (event: ReactMouseEvent<HTMLDivElement>) => {
    if (!openSubmenuId) return;
    const sub = submenuRef.current;
    if (!sub) return;
    if (!isInSafeTriangle(event.clientX, event.clientY)) {
      safeAnchorPointRef.current = { x: event.clientX, y: event.clientY };
    }
  };

  const handleSubmenuMouseEnter = () => {
    clearTimers();
  };

  const handleMenuMouseLeave = () => {
    if (!openSubmenuId) {
      if (openTimerRef.current !== null) {
        window.clearTimeout(openTimerRef.current);
        openTimerRef.current = null;
      }
      return;
    }
    if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current);
    closeTimerRef.current = window.setTimeout(() => {
      closeTimerRef.current = null;
      setOpenSubmenuId(null);
      setSubmenuAnchor(null);
    }, SUBMENU_CLOSE_DELAY_MS);
  };

  const moveFocus = (container: HTMLDivElement | null, event: KeyboardEvent<HTMLDivElement>, direction: 1 | -1) => {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    event.preventDefault();
    const buttons = [...(container?.querySelectorAll<HTMLButtonElement>('.tree-menu-item:not(:disabled)') ?? [])];
    if (buttons.length === 0) return;
    const current = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const next = (current + direction + buttons.length) % buttons.length;
    buttons[next]?.focus();
  };

  const renderItem = (item: ContextMenuItem, isSubmenuItem = false) => {
    const hasChildren = Boolean(item.children && item.children.length > 0);
    const isSubOpen = openSubmenuId === item.id;
    return (
      <Fragment key={item.id}>
        {item.separator ? <div className="tree-menu-sep" role="separator" /> : null}
        <button
          ref={(node) => {
            if (!isSubmenuItem) itemRefs.current[item.id] = node;
          }}
          type="button"
          role="menuitem"
          aria-haspopup={hasChildren ? 'menu' : undefined}
          aria-expanded={hasChildren ? isSubOpen : undefined}
          className={cx('tree-menu-item', item.danger && 'is-danger', isSubOpen && 'is-submenu-open')}
          style={item.indent ? { paddingLeft: 12 + item.indent * 16 } : undefined}
          disabled={item.disabled}
          onMouseEnter={!isSubmenuItem ? (event) => scheduleSwitchOrClose(item, event) : undefined}
          onKeyDown={(event) => {
            if (!isSubmenuItem && hasChildren && event.key === 'ArrowRight') {
              event.preventDefault();
              event.stopPropagation();
              openSubmenuImmediate(item, event.currentTarget);
              window.requestAnimationFrame(() => {
                submenuRef.current?.querySelector<HTMLButtonElement>('.tree-menu-item:not(:disabled)')?.focus();
              });
            } else if (isSubmenuItem && event.key === 'ArrowLeft') {
              event.preventDefault();
              event.stopPropagation();
              const parentId = openSubmenuId;
              setOpenSubmenuId(null);
              setSubmenuAnchor(null);
              if (parentId) itemRefs.current[parentId]?.focus();
            }
          }}
          onClick={(event) => {
            if (hasChildren) {
              safeAnchorPointRef.current = { x: event.clientX, y: event.clientY };
              openSubmenuImmediate(item, event.currentTarget);
              return;
            }
            if (!item.keepOpen) closeRef.current();
            item.onSelect?.();
          }}
        >
          {item.checked === undefined ? (
            <span className="tree-menu-icon">
              {item.icon ? <Icon name={item.icon} size={18} /> : null}
            </span>
          ) : (
            <span className="tree-menu-icon">
              {item.checked ? <Icon name="check" size={18} /> : null}
            </span>
          )}
          <span className="tree-menu-label">{item.label}</span>
          {hasChildren ? (
            <span className="tree-menu-arrow">
              <Icon name="chevron-right" size={18} />
            </span>
          ) : null}
        </button>
      </Fragment>
    );
  };

  return createPortal(
    <>
      <div
        ref={menuRef}
        className="tree-menu"
        role="menu"
        aria-label={label}
        style={{ left: x, top: y }}
        onMouseMove={handleParentMouseMove}
        onMouseLeave={handleMenuMouseLeave}
        onKeyDown={(event) => moveFocus(menuRef.current, event, event.key === 'ArrowUp' ? -1 : 1)}
      >
        {title ? <div className="tree-menu-title">{title}</div> : null}
        {items.map((item) => renderItem(item, false))}
      </div>
      {activeParentItem ? (
        <div
          ref={submenuRef}
          className="tree-menu tree-submenu"
          role="menu"
          aria-label={activeParentItem.submenuTitle ?? activeParentItem.label}
          style={{ left: submenuPos.left, top: submenuPos.top }}
          onMouseEnter={handleSubmenuMouseEnter}
          onMouseLeave={handleMenuMouseLeave}
          onKeyDown={(event) => moveFocus(submenuRef.current, event, event.key === 'ArrowUp' ? -1 : 1)}
        >
          {activeParentItem.submenuTitle ? (
            <div className="tree-menu-title">{activeParentItem.submenuTitle}</div>
          ) : null}
          {activeParentItem.children!.map((child) => renderItem(child, true))}
        </div>
      ) : null}
    </>,
    document.body,
  );
};
