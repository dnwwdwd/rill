import { useCallback, useEffect, useRef } from 'react';

// 拖拽时容器边缘自动滚动（REQ-057）：指针进入容器上/下 56px 边缘区后，
// 按靠近程度渐进加速滚动。dragover 事件在拖拽期间持续触发，用它刷新
// 指针位置；requestAnimationFrame 循环负责实际滚动，drag 结束调用 stop。
// getContainer 允许在挂载后变化（如设置弹窗的滚动容器），内部用 ref 保存。
export const useDragAutoScroll = (getContainer: () => HTMLElement | null) => {
  const getContainerRef = useRef(getContainer);
  getContainerRef.current = getContainer;
  const frameRef = useRef<number | null>(null);
  const pointerRef = useRef<number | null>(null);

  const stop = useCallback(() => {
    if (frameRef.current != null) {
      cancelAnimationFrame(frameRef.current);
      frameRef.current = null;
    }
    pointerRef.current = null;
  }, []);

  const tick = useCallback(() => {
    const container = getContainerRef.current();
    const pointer = pointerRef.current;
    if (!container || pointer == null) {
      frameRef.current = null;
      return;
    }
    const rect = container.getBoundingClientRect();
    const zone = 56;
    const maxSpeed = 16;
    let delta = 0;
    const fromTop = pointer - rect.top;
    const fromBottom = rect.bottom - pointer;
    if (fromTop >= 0 && fromTop < zone) {
      delta = -Math.ceil(((zone - fromTop) / zone) * maxSpeed);
    } else if (fromBottom >= 0 && fromBottom < zone) {
      delta = Math.ceil(((zone - fromBottom) / zone) * maxSpeed);
    }
    if (delta !== 0) container.scrollTop += delta;
    frameRef.current = requestAnimationFrame(tick);
  }, []);

  const begin = useCallback(() => {
    if (frameRef.current == null) frameRef.current = requestAnimationFrame(tick);
  }, [tick]);

  const update = useCallback((clientY: number) => {
    pointerRef.current = clientY;
  }, []);

  // 卸载兜底：组件销毁时停止循环。
  useEffect(() => stop, [stop]);

  return { begin, update, stop };
};
