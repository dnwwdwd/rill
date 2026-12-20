import { useEffect, useState } from 'react';
import type { Folder } from '@/api/types';
import { Button, Field, Modal } from '@/components/ui';
import { useSourcesStore } from '@/stores/sourcesStore';
import { flattenFolders, folderOptionLabel, folderSubtreeIds } from '@/utils/folders';

interface FolderEditDialogProps {
  open: boolean;
  /** null = 新建分组（无父节点，根目录）。 */
  folder: Folder | null;
  onClose: () => void;
}

export const FolderEditDialog = ({ open, folder, onClose }: FolderEditDialogProps) => {
  const folders = useSourcesStore((state) => state.folders);
  const createFolder = useSourcesStore((state) => state.createFolder);
  const renameFolder = useSourcesStore((state) => state.renameFolder);
  const removeFolder = useSourcesStore((state) => state.removeFolder);
  const [name, setName] = useState('');
  const [parent, setParent] = useState('none');
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const creating = folder == null;

  useEffect(() => {
    if (!open) return;
    setName(folder?.name ?? '');
    setParent(folder?.parent_id != null ? String(folder.parent_id) : 'none');
    setConfirming(false);
    setBusy(false);
  }, [open, folder]);

  if (!open) return null;

  const blocked = folder ? folderSubtreeIds(folders, folder.id) : new Set<number>();
  const parentOptions = flattenFolders(folders).filter((node) => !blocked.has(node.folder.id));

  const save = async () => {
    if (!name.trim() || busy) return;
    setBusy(true);
    if (creating) {
      // 用户要求：设置里新增分组固定为根目录（无父节点），层级关系交给拖拽。
      const created = await createFolder(name.trim(), null);
      setBusy(false);
      if (created) onClose();
      return;
    }
    const updated = await renameFolder(folder!.id, name.trim(), parent === 'none' ? null : Number(parent));
    setBusy(false);
    if (updated) onClose();
  };

  const remove = async () => {
    if (busy || creating) return;
    setBusy(true);
    await removeFolder(folder!.id);
    setBusy(false);
    onClose();
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={creating ? '新增分组' : '编辑分组'}
      footer={
        confirming ? (
          <>
            <span className="modal-foot-note">分组内的源会移到未分组。</span>
            <Button onClick={() => setConfirming(false)}>取消</Button>
            <Button variant="danger" disabled={busy} onClick={() => { void remove(); }}>确认删除</Button>
          </>
        ) : (
          <>
            {creating ? null : (
              <Button variant="danger" icon="trash" onClick={() => setConfirming(true)}>删除分组</Button>
            )}
            <Button onClick={onClose}>取消</Button>
            <Button variant="primary" onClick={() => { void save(); }} disabled={busy || !name.trim()}>
              {busy ? '正在保存' : creating ? '新建' : '保存'}
            </Button>
          </>
        )
      }
    >
      <div className="edit-source-form">
        <Field label="分组名称">
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => { if (event.key === 'Enter') void save(); }}
            maxLength={200}
            autoFocus
            aria-label="分组名称"
          />
        </Field>
        {creating ? null : (
        <Field label="上级分组">
          <select value={parent} onChange={(event) => setParent(event.target.value)} aria-label="上级分组">
            <option value="none">无（根目录）</option>
            {parentOptions.map((node) => (
              <option key={node.folder.id} value={node.folder.id}>{folderOptionLabel(node)}</option>
            ))}
          </select>
        </Field>
        )}
      </div>
    </Modal>
  );
};
