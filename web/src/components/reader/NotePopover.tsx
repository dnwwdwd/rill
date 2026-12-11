import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { ItemNote } from '@/api/types';
import { Button, Icon, IconButton } from '@/components/ui';
import { cx } from '@/utils/cx';

export interface NoteAnchor {
  top: number;
  left: number;
}

const COLORS: Array<{ value: ItemNote['color']; label: string }> = [
  { value: 'yellow', label: '黄色' },
  { value: 'green', label: '绿色' },
  { value: 'blue', label: '蓝色' },
  { value: 'pink', label: '粉色' },
];

const POPOVER_WIDTH = 340;

const clampAnchor = (anchor: NoteAnchor) => {
  const margin = 12;
  const width = Math.min(POPOVER_WIDTH, window.innerWidth - margin * 2);
  const left = Math.min(
    Math.max(anchor.left, width / 2 + margin),
    window.innerWidth - width / 2 - margin,
  );
  const top = Math.min(Math.max(anchor.top, margin), Math.max(margin, window.innerHeight - 320));
  return { top, left, width };
};

const PopoverShell = ({
  anchor,
  label,
  onClose,
  children,
}: {
  anchor: NoteAnchor;
  label: string;
  onClose: () => void;
  children: React.ReactNode;
}) => {
  const position = clampAnchor(anchor);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  return createPortal(
    <div
      className="note-popover-layer"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <section
        className="note-popover"
        style={{ top: position.top, left: position.left, width: position.width }}
        role="dialog"
        aria-label={label}
        onMouseDown={(event) => event.stopPropagation()}
      >
        {children}
      </section>
    </div>,
    document.body,
  );
};

interface NoteViewPopoverProps {
  note: ItemNote;
  anchor: NoteAnchor;
  onClose: () => void;
  onEdit: () => void;
  onDelete: () => Promise<void>;
}

export const NoteViewPopover = ({ note, anchor, onClose, onEdit, onDelete }: NoteViewPopoverProps) => (
  <PopoverShell anchor={anchor} label="笔记" onClose={onClose}>
    <div className={cx('note-popover-inner', `is-${note.color}`)}>
      <header className="note-popover-head">
        <span className="note-popover-title"><Icon name="message-circle" size={14} /> 笔记</span>
        <div className="note-popover-actions">
          <IconButton icon="pencil" label="编辑笔记" size={16} onClick={onEdit} />
          <IconButton icon="trash" label="删除笔记" size={16} onClick={() => { void onDelete(); }} />
          <IconButton icon="x" label="关闭笔记" size={16} onClick={onClose} />
        </div>
      </header>
      {note.quote ? <blockquote className="note-popover-quote">{note.quote}</blockquote> : null}
      {note.note
        ? <p className="note-popover-copy">{note.note}</p>
        : <p className="note-popover-empty">只有高亮，还没有写想法。</p>}
    </div>
  </PopoverShell>
);

interface NoteEditorPopoverProps {
  note?: ItemNote;
  quote?: string;
  anchor: NoteAnchor;
  onCancel: () => void;
  onSave: (input: { quote: string; note: string; color: ItemNote['color'] }) => Promise<void>;
  onDelete?: () => Promise<void>;
}

export const NoteEditorPopover = ({
  note,
  quote = '',
  anchor,
  onCancel,
  onSave,
  onDelete,
}: NoteEditorPopoverProps) => {
  const [quoteValue, setQuoteValue] = useState(note?.quote ?? quote);
  const [noteValue, setNoteValue] = useState(note?.note ?? '');
  const [color, setColor] = useState<ItemNote['color']>(note?.color ?? 'yellow');
  const [busy, setBusy] = useState(false);
  const noteRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    noteRef.current?.focus({ preventScroll: true });
  }, []);

  const canSave = !busy && (quoteValue.trim() !== '' || noteValue.trim() !== '');
  const save = async () => {
    if (!canSave) return;
    setBusy(true);
    await onSave({ quote: quoteValue, note: noteValue, color });
    setBusy(false);
  };

  return (
    <PopoverShell anchor={anchor} label={note ? '编辑笔记' : '添加笔记'} onClose={onCancel}>
      <div className={cx('note-popover-inner', `is-${color}`)}>
        <header className="note-popover-head">
          <span className="note-popover-title">
            <Icon name="pencil" size={14} /> {note ? '编辑笔记' : '添加笔记'}
          </span>
          <div className="note-popover-actions">
            <IconButton icon="x" label="关闭" size={16} onClick={onCancel} />
          </div>
        </header>
        <textarea
          className="note-popover-input"
          value={quoteValue}
          onChange={(event) => setQuoteValue(event.target.value)}
          placeholder="摘录（可留空）"
          aria-label="摘录"
          rows={2}
          maxLength={4000}
        />
        <textarea
          ref={noteRef}
          className="note-popover-input"
          value={noteValue}
          onChange={(event) => setNoteValue(event.target.value)}
          placeholder="写下你的想法"
          aria-label="笔记"
          rows={3}
          maxLength={20000}
        />
        <div className="note-popover-foot">
          <div className="note-colors" role="group" aria-label="高亮颜色">
            {COLORS.map((entry) => (
              <button
                type="button"
                key={entry.value}
                className={cx('note-color', `is-${entry.value}`, color === entry.value && 'is-active')}
                aria-label={entry.label}
                aria-pressed={color === entry.value}
                onClick={() => setColor(entry.value)}
              />
            ))}
          </div>
          {note && onDelete ? (
            <Button size="sm" variant="danger" disabled={busy} onClick={() => { void onDelete(); }}>删除</Button>
          ) : null}
          <Button size="sm" onClick={onCancel}>取消</Button>
          <Button size="sm" variant="primary" disabled={!canSave} onClick={() => { void save(); }}>
            {busy ? '保存中' : '保存'}
          </Button>
        </div>
      </div>
    </PopoverShell>
  );
};
