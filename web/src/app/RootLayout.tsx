import { Suspense, useEffect } from 'react';
import { Outlet } from 'react-router-dom';
import { ToastHost } from '@/components/ui';
import { useAppTheme } from '@/hooks/useAppTheme';
import { useAuthStore } from '@/stores/authStore';
import { useSettingsStore } from '@/stores/settingsStore';

export const RootLayout = () => {
  const bootstrap = useAuthStore((state) => state.bootstrap);
  const settings = useSettingsStore((state) => state.settings);
  useAppTheme(settings);

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  return (
    <div className="app-shell">
      {/* 路由分包首次加载时不再渲染空白：给一个轻量、不遮挡布局的骨架，
          避免切页时整屏白一下（2026-12-14）。骨架用延迟出现，命中缓存的
          分包不会闪。 */}
      <Suspense fallback={<div className="route-skeleton" aria-hidden="true"><span /><span /><span /></div>}>
        <Outlet />
      </Suspense>
      <ToastHost />
    </div>
  );
};
