import { useEffect, useState } from 'react';
import type { ItemNote } from '@/api/types';
import { Button, Icon, IconButton } from '@/components/ui';
import { useReaderStore } from '@/stores/readerStore';
import { cx } from '@/utils/cx';

const COLORS: Array<{ value: ItemNote['color']; label: string }> = [
  { value: 'yellow', label: '黄色' },
  { value: 'green', label: '绿色' },
  { value: 'blue', label: '蓝色' },
  { value: 'pink', label: '粉色' },
];

interface NotesPanelProps {
  itemId: number;
  notes: ItemNote[];
  getQuote: () => string;
  onClose?: () => void;
}

export const NotesPanel = ({
  itemId,
  notes,
  getQuote,
}: NotesPanelProps) => {
  const createNote = useReaderStore((state) => state.createNote);
  const updateNote = useReaderStore((state) => state.updateNote);
  const deleteNote = useReaderStore((state) => state.deleteNote);
  const [composerOpen, setComposerOpen] = useState(notes.length === 0);
  const [quote, setQuote] = useState(() => (notes.length === 0 ? getQuote() : ''));
  const [note, setNote] = useState('');
  const [color, setColor] = useState<ItemNote['color']>('yellow');
  const [editingId, setEditingId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (notes.length === 0) {
      setComposerOpen(true);
      setQuote((prev) => prev || getQuote());
    }
  }, [itemId, notes.length, getQuote]);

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
    if (notes.length > 0) setComposerOpen(false);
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
    setQuote('');
    setNote('');
    setEditingId(null);
    setComposerOpen(false);
  };

  return (
    <section className="article-notes" aria-label="笔记">
      <div className="article-notes-head">
        <span><Icon name="pencil" size={16} /> 笔记{notes.length > 0 ? ` (${notes.length})` : ''}</span>
        {notes.length > 0 && !composerOpen ? (
          <button type="button" className="text-link" onClick={openComposer}>添加</button>
        ) : null}
      </div>
      {composerOpen ? (
        <div className="note-composer">
          <textarea
            value={quote}
            onChange={(event) => setQuote(event.target.value)}
            placeholder="摘录"
            aria-label="摘录"
            rows={2}
            maxLength={4000}
          />
          <textarea
            value={note}
            onChange={(event) => setNote(event.target.value)}
            placeholder="笔记"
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
            {notes.length > 0 ? <Button size="sm" onClick={closeComposer}>取消</Button> : null}
            <Button size="sm" variant="primary" disabled={busy || (!quote.trim() && !note.trim())} onClick={() => { void save(); }}>
              {busy ? '保存中' : '保存'}
            </Button>
          </div>
        </div>
      ) : null}
      {notes.length > 0 ? (
        <div className="note-list">
          {notes.map((entry) => (
            <article key={entry.id} className={cx('note-row', `is-${entry.color}`)}>
              {entry.quote ? <blockquote>{entry.quote}</blockquote> : null}
              {entry.note ? <p>{entry.note}</p> : null}
              <div className="note-row-actions">
                <IconButton icon="pencil" label="编辑笔记" size={14} onClick={() => edit(entry)} />
                <IconButton icon="trash" label="删除笔记" size={14} onClick={() => { void deleteNote(itemId, entry.id); }} />
              </div>
            </article>
          ))}
        </div>
      ) : null}
    </section>
  );
};
