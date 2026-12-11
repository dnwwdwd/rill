import type { ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { IconButton, Wordmark } from '@/components/ui';

interface MobileTopbarProps {
  title: string;
  backTo?: string;
  onBack?: () => void;
  right?: ReactNode;
  showBrand?: boolean;
}

export const MobileTopbar = ({ title, backTo, onBack, right, showBrand = false }: MobileTopbarProps) => {
  const navigate = useNavigate();
  // 顶部返回与安卓系统返回手势保持同一语义：优先浏览器历史后退，
  // 栈里没有上一页（首次落地）时才落到 backTo 兜底路由。
  const handleBack = () => {
    if (onBack) {
      onBack();
      return;
    }
    const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0;
    if (idx > 0) {
      navigate(-1);
    } else if (backTo) {
      navigate(backTo);
    }
  };
  return (
    <header className="mobile-bar">
      <div className="mobile-bar-left">
        {backTo || onBack ? (
          <IconButton icon="arrow-left" label="返回" onClick={handleBack} />
        ) : (
          <IconButton icon="menu" label="订阅源" onClick={() => navigate('/subscribe')} />
        )}
        <div className="mobile-bar-title">
          {showBrand ? <Wordmark small /> : null}
          {showBrand ? <span className="mobile-sep">/</span> : null}
          <span>{title}</span>
        </div>
      </div>
      <div className="mobile-bar-right">{right}</div>
    </header>
  );
};
