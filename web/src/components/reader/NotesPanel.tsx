import { useEffect, useRef, useState } from 'react';
import type { ItemNote } from '@/api/types';
import { Button, Icon, IconButton, Modal } from '@/components/ui';
import { useReaderStore } from '@/stores/readerStore';
import { cx } from '@/utils/cx';

const COLORS: Array<{ value: ItemNote['color']; label: string }> = [
  { value: 'yellow', label: '黄色' },
  { value: 'green', label: '绿色' },
  { value: 'blue', label: '蓝色' },
  { value: 'pink', label: '粉色' },
];

interface NotesPanelProps {
  open: boolean;
  onClose: () => void;
  itemId: number;
  notes: ItemNote[];
  /** 返回最近一次正文选区；从工具栏打开时用它回填编辑器。 */
  getQuote: () => string;
  /** 只返回当前正文选区，不兜底历史选区，用于编辑器打开后的实时回填。 */
  getSelectedText: () => string;
}

export const NotesPanel = ({
  open,
  onClose,
  itemId,
  notes,
  getQuote,
  getSelectedText,
}: NotesPanelProps) => {
  const createNote = useReaderStore((state) => state.createNote);
  const updateNote = useReaderStore((state) => state.updateNote);
  const deleteNote = useReaderStore((state) => state.deleteNote);
  const [quote, setQuote] = useState('');
  const [note, setNote] = useState('');
  const [color, setColor] = useState<ItemNote['color']>('yellow');
  const [editingId, setEditingId] = useState<number | null>(null);
  const [composerOpen, setComposerOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const composerRef = useRef<HTMLDivElement>(null);
  const noteRef = useRef<HTMLTextAreaElement>(null);
  const initializedOpenRef = useRef(false);

  // 从工具栏打开时：有正文选区就直接进入编辑；没有笔记时也直接展开编辑器。
  // 有笔记且无选区则先看列表，避免每次打开都盖住已有内容。
  useEffect(() => {
    if (!open) {
      initializedOpenRef.current = false;
      setComposerOpen(false);
      setQuote('');
      setNote('');
      setEditingId(null);
      return;
    }
    if (initializedOpenRef.current) return;
    initializedOpenRef.current = true;
    const selected = getQuote();
    if (selected) {
      setQuote(selected);
      setComposerOpen(true);
    } else if (notes.length === 0) {
      setComposerOpen(true);
    }
  }, [getQuote, notes.length, open]);

  // 编辑器开着时，继续选中正文会实时更新摘录，符合「选中后自动填入」。
  useEffect(() => {
    if (!open || !composerOpen || editingId !== null) return undefined;
    const fillFromSelection = () => {
      const selected = getSelectedText();
      if (selected) setQuote(selected);
    };
    document.addEventListener('selectionchange', fillFromSelection);
    return () => document.removeEventListener('selectionchange', fillFromSelection);
  }, [composerOpen, editingId, getSelectedText, open]);

  useEffect(() => {
    if (!open || !composerOpen) return undefined;
    const frame = window.requestAnimationFrame(() => {
      noteRef.current?.focus({ preventScroll: true });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [composerOpen, open]);

  const openComposer = () => {
    setQuote(getQuote());
    setNote('');
    setColor('yellow');
    setEditingId(null);
    setComposerOpen(true);
  };

  const closeComposer = () => {
    setQuote('');
    setNote('');
    setEditingId(null);
    setComposerOpen(false);
  };

  const edit = (entry: ItemNote) => {
    setEditingId(entry.id);
    setQuote(entry.quote);
    setNote(entry.note);
    setColor(entry.color);
    setComposerOpen(true);
  };

  const save = async () => {
    if (busy || (!quote.trim() && !note.trim())) return;
    setBusy(true);
    if (editingId != null) {
      await updateNote(itemId, editingId, { quote, note, color });
    } else {
      await createNote(itemId, { quote, note, color });
    }
    setBusy(false);
    closeComposer();
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="笔记与高亮"
      subtitle={notes.length > 0 ? `${notes.length} 条` : undefined}
    >
      <div className="notes-dialog">
        {composerOpen ? (
          <div className="note-composer" ref={composerRef}>
            <textarea
              value={quote}
              onChange={(event) => setQuote(event.target.value)}
              placeholder="摘录（可选）"
              aria-label="摘录"
              rows={2}
              maxLength={4000}
            />
            <textarea
              ref={noteRef}
              value={note}
              onChange={(event) => setNote(event.target.value)}
              placeholder="写下你的想法"
              aria-label="笔记"
              rows={3}
              maxLength={20000}
            />
            <div className="note-composer-foot">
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
              <Button size="sm" onClick={closeComposer}>取消</Button>
              <Button size="sm" variant="primary" disabled={busy || (!quote.trim() && !note.trim())} onClick={() => { void save(); }}>
                {busy ? '保存中' : '保存'}
              </Button>
            </div>
          </div>
        ) : (
          <div className="notes-dialog-tools">
            <Button size="sm" icon="plus" onClick={openComposer}>添加笔记</Button>
          </div>
        )}

        {notes.length > 0 ? (
          <div className="note-list">
            {notes.map((entry) => (
              <article key={entry.id} className={cx('note-row', `is-${entry.color}`)}>
                {entry.quote ? <blockquote>{entry.quote}</blockquote> : null}
                {entry.note ? <p>{entry.note}</p> : null}
                <div className="note-row-actions">
                  <IconButton icon="pencil" label="编辑笔记" size={13} onClick={() => edit(entry)} />
                  <IconButton icon="trash" label="删除笔记" size={13} onClick={() => { void deleteNote(itemId, entry.id); }} />
                </div>
              </article>
            ))}
          </div>
        ) : composerOpen ? null : (
          <p className="notes-dialog-empty"><Icon name="bookmark" size={14} /> 还没有笔记</p>
        )}
      </div>
    </Modal>
  );
};
