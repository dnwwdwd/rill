import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router-dom';
import '@fontsource/geist/400.css';
import '@fontsource/geist/500.css';
import '@fontsource/geist/600.css';
import '@fontsource/geist/700.css';
import { router } from '@/app/router';
import '@/styles/index.css';

// 覆盖安装升级后，旧会话仍在内存里，懒加载会去请求已被替换的旧 chunk
// （Failed to fetch dynamically imported module）。此时自动刷新一次加载
// 新版本资源；时间戳防抖避免新版本自身异常时陷入刷新循环。
window.addEventListener('vite:preloadError', (event) => {
  const key = 'rill.preloadReloadAt';
  const last = Number(window.sessionStorage.getItem(key) ?? 0);
  if (Number.isFinite(last) && Date.now() - last < 15000) return;
  window.sessionStorage.setItem(key, String(Date.now()));
  event.preventDefault();
  window.location.reload();
});

const root = document.getElementById('root');
if (!root) throw new Error('缺少 #root 挂载节点');

createRoot(root).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
