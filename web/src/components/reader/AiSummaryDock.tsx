import { useState } from 'react';
import type { AiSummary as AiSummaryType } from '@/api/types';
import { AiSummary } from '@/components/reader/AiSummary';
import { Icon, Modal } from '@/components/ui';

interface AiSummaryDockProps {
  summary?: AiSummaryType;
  onGenerate: () => void;
  busy?: boolean;
  streamText?: string;
  canGenerate?: boolean;
  disabledReason?: string;
}

/** 阅读页右下角的 AI 摘要入口；摘要内容只在弹窗中展示。 */
export const AiSummaryDock = ({
  summary,
  onGenerate,
  busy = false,
  streamText,
  canGenerate = true,
  disabledReason,
}: AiSummaryDockProps) => {
  const [open, setOpen] = useState(false);

  return (
    <>
      <button
        type="button"
        className="ai-summary-fab"
        aria-label="AI 摘要"
        data-tooltip="AI 摘要"
        onClick={() => setOpen(true)}
      >
        <Icon name="ai-summary" size={20} />
      </button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="AI 摘要"
        subtitle={busy ? '正在生成' : undefined}
      >
        <AiSummary
          summary={summary}
          onGenerate={onGenerate}
          busy={busy}
          streamText={streamText}
          canGenerate={canGenerate}
          disabledReason={disabledReason}
          showHead={false}
          className="is-dialog"
        />
      </Modal>
    </>
  );
};
