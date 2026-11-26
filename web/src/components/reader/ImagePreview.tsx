import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { PointerEvent as ReactPointerEvent } from 'react';
import { IconButton } from '@/components/ui/Button';
import { Icon } from '@/components/ui/Icon';
import { cx } from '@/utils/cx';

export interface PreviewImage {
  src: string;
  alt?: string;
}

interface ImagePreviewProps {
  images: PreviewImage[];
  initialIndex?: number;
  onClose: () => void;
}

const MIN_ZOOM = 0.5;
const MAX_ZOOM = 4;
const ZOOM_STEP = 1.25;

const clampZoom = (value: number) => Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, Math.round(value * 100) / 100));

/**
 * 正文图片预览：同一篇文章内的图片可以左右切换，支持按钮、滚轮、
 * 双击与键盘缩放，放大后可拖动画面。
 */
export const ImagePreview = ({ images, initialIndex = 0, onClose }: ImagePreviewProps) => {
  const [index, setIndex] = useState(() => Math.min(Math.max(initialIndex, 0), Math.max(images.length - 1, 0)));
  const [zoom, setZoom] = useState(1);
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const [dragging, setDragging] = useState(false);
  const dragRef = useRef<{ pointerId: number; startX: number; startY: number; baseX: number; baseY: number } | null>(null);
  const viewportRef = useRef<HTMLDivElement>(null);
  const current = images[index];

  const resetView = useCallback(() => {
    setZoom(1);
    setOffset({ x: 0, y: 0 });
  }, []);

  const changeZoom = useCallback((next: number) => {
    const value = clampZoom(next);
    setZoom(value);
    if (value <= 1) setOffset({ x: 0, y: 0 });
  }, []);

  const goTo = useCallback((next: number) => {
    if (images.length < 2) return;
    setIndex(((next % images.length) + images.length) % images.length);
    resetView();
  }, [images.length, resetView]);

  useEffect(() => {
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.body.style.overflow = previous;
    };
  }, []);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      switch (event.key) {
        case 'Escape':
          event.preventDefault();
          onClose();
          break;
        case 'ArrowLeft':
          event.preventDefault();
          goTo(index - 1);
          break;
        case 'ArrowRight':
          event.preventDefault();
          goTo(index + 1);
          break;
        case '+':
        case '=':
          event.preventDefault();
          changeZoom(zoom * ZOOM_STEP);
          break;
        case '-':
          event.preventDefault();
          changeZoom(zoom / ZOOM_STEP);
          break;
        case '0':
          event.preventDefault();
          resetView();
          break;
        default:
          break;
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [changeZoom, goTo, index, onClose, resetView, zoom]);

  useEffect(() => {
    const node = viewportRef.current;
    if (!node) return undefined;
    const onWheel = (event: WheelEvent) => {
      event.preventDefault();
      changeZoom(zoom * (event.deltaY < 0 ? 1.12 : 1 / 1.12));
    };
    node.addEventListener('wheel', onWheel, { passive: false });
    return () => node.removeEventListener('wheel', onWheel);
  }, [changeZoom, zoom]);

  const onPointerDown = (event: ReactPointerEvent<HTMLImageElement>) => {
    if (zoom <= 1) return;
    event.preventDefault();
    dragRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      baseX: offset.x,
      baseY: offset.y,
    };
    event.currentTarget.setPointerCapture?.(event.pointerId);
    setDragging(true);
  };

  const onPointerMove = (event: ReactPointerEvent<HTMLImageElement>) => {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    setOffset({
      x: drag.baseX + event.clientX - drag.startX,
      y: drag.baseY + event.clientY - drag.startY,
    });
  };

  const endDrag = (event: ReactPointerEvent<HTMLImageElement>) => {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    event.currentTarget.releasePointerCapture?.(event.pointerId);
    dragRef.current = null;
    setDragging(false);
  };

  if (!current) return null;

  return createPortal(
    <div
      className="image-preview"
      role="dialog"
      aria-modal="true"
      aria-label="图片预览"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div className="image-preview-viewport" ref={viewportRef}>
        <img
          src={current.src}
          alt={current.alt ?? ''}
          className={cx('image-preview-image', zoom > 1 && 'is-zoomed', dragging && 'is-dragging')}
          style={{ transform: `translate(${offset.x}px, ${offset.y}px) scale(${zoom})` }}
          draggable={false}
          referrerPolicy="no-referrer"
          onDoubleClick={() => changeZoom(zoom > 1 ? 1 : 2)}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={endDrag}
          onPointerCancel={endDrag}
        />
      </div>

      {images.length > 1 ? (
        <>
          <button type="button" className="image-preview-nav is-prev" aria-label="上一张" onClick={() => goTo(index - 1)}>
            <Icon name="chevron-left" size={28} />
          </button>
          <button type="button" className="image-preview-nav is-next" aria-label="下一张" onClick={() => goTo(index + 1)}>
            <Icon name="chevron-right" size={28} />
          </button>
        </>
      ) : null}

      <div className="image-preview-footer" onMouseDown={(event) => event.stopPropagation()}>
        {current.alt ? <p className="image-preview-caption">{current.alt}</p> : null}
        <div className="image-preview-toolbar" role="toolbar" aria-label="图片预览工具">
          {images.length > 1 ? <span className="image-preview-count">{index + 1} / {images.length}</span> : null}
          <IconButton icon="zoom-out" label="缩小" onClick={() => changeZoom(zoom / ZOOM_STEP)} disabled={zoom <= MIN_ZOOM} />
          <button type="button" className="image-preview-zoom" aria-label="重置缩放" onClick={resetView}>
            {Math.round(zoom * 100)}%
          </button>
          <IconButton icon="zoom-in" label="放大" onClick={() => changeZoom(zoom * ZOOM_STEP)} disabled={zoom >= MAX_ZOOM} />
          <IconButton icon="x" label="关闭图片预览" onClick={onClose} />
        </div>
      </div>
    </div>,
    document.body,
  );
};
