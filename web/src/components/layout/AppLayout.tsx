import { useEffect } from 'react';
import { Outlet, useLocation } from 'react-router-dom';
import { CommandPalette } from '@/components/layout/CommandPalette';
import { MobileNav } from '@/components/layout/MobileNav';
import { Sidebar } from '@/components/layout/Sidebar';
import { SettingsDialog } from '@/components/settings/SettingsDialog';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useAppTheme } from '@/hooks/useAppTheme';
import { useAuthStore } from '@/stores/authStore';
import { useReaderStore } from '@/stores/readerStore';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { useUiStore } from '@/stores/uiStore';

export const AppLayout = () => {
  // 折叠屏展开与平板使用平行视窗：左侧常驻订阅源，右侧列表/正文二选一。
  // 600px 以下是普通手机，保留底部导航；760px 以下设置仍走移动端两级页面。
  const isPhone = useMediaQuery('(max-width: 600px)');
  const isTablet = useMediaQuery('(max-width: 1040px)');
  const isCompact = useMediaQuery('(max-width: 760px)');
  const location = useLocation();
  const readingDetail = /^\/items\/[^/]+/.test(location.pathname);
  const filter = useReaderStore((state) => state.filter);
  const parallelSourcesOpen = useUiStore((state) => state.parallelSourcesOpen);
  const isParallel = !isPhone && isTablet;
  const readerRoute = location.pathname === '/' || /^\/items\/[^/]+/.test(location.pathname);
  // 平行视窗是两级结构：订阅源列表 → 文章列表 + 正文。
  // 从订阅源点进某个源/分组或打开文章后隐藏订阅源栏；返回订阅源时重新展开，
  // 但保留当前源筛选，不重置成「全部」。
  const showSidebar = !isPhone && !(
    isParallel
    && readerRoute
    && (
      readingDetail
      || (!parallelSourcesOpen && (filter.type === 'source' || filter.type === 'folder'))
    )
  );
  const settings = useSettingsStore((state) => state.settings);
  const loadSettings = useSettingsStore((state) => state.load);
  const loadSources = useSourcesStore((state) => state.load);
  const loadStats = useReaderStore((state) => state.loadStats);
  const notify = useUiStore((state) => state.notify);
  const authStatus = useAuthStore((state) => state.status);
  useAppTheme(settings);

  useEffect(() => {
    void loadSettings();
    void loadSources();
    void loadStats();
  }, [loadSettings, loadSources, loadStats]);

  // 关注源的未读 dot 依赖源列表的 unread_count；定时抓取发生在服务端，
  // 页面需要轻量轮询才能在保持打开时看到新 dot。
  useEffect(() => {
    if (authStatus !== 'authenticated') return;
    const refresh = () => {
      if (document.visibilityState !== 'visible') return;
      void useSourcesStore.getState().load(true);
      void useReaderStore.getState().loadStats();
    };
    const timer = window.setInterval(refresh, 60_000);
    document.addEventListener('visibilitychange', refresh);
    // 手动刷新/批量重试成功后重拉条目列表：条目列表只在筛选变化时加载，
    // 不补这一次的话，刚抓到的邮件/文章在当前视图里不会出现。
    const onSourceRefreshed = () => {
      void useReaderStore.getState().loadItems(true);
      void useReaderStore.getState().loadStats();
    };
    window.addEventListener('rill:source-refreshed', onSourceRefreshed);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', refresh);
      window.removeEventListener('rill:source-refreshed', onSourceRefreshed);
    };
  }, [authStatus]);

  useEffect(() => {
    const onUnauthorized = () => {
      notify('会话已过期，请重新登录');
      void useAuthStore.getState().logout();
      useUiStore.getState().closeSettings();
      useReaderStore.getState().reset();
      useSourcesStore.getState().reset();
      useSettingsStore.getState().reset();
    };
    window.addEventListener('rill:unauthorized', onUnauthorized);
    return () => window.removeEventListener('rill:unauthorized', onUnauthorized);
  }, [notify]);

  return (
    <div className="app-layout">
      {showSidebar ? <Sidebar /> : null}
      <div className="app-main">
        <Outlet />
        {isPhone && !readingDetail ? <MobileNav /> : null}
      </div>
      {!isCompact ? <SettingsDialog /> : null}
      <CommandPalette />
    </div>
  );
};
