import type { Folder, Source } from '@/api/types';
import type { ReaderFilter } from '@/types/ui';

// REQ-060：标题最多显示 15 字（超出省略）。列表与正文页标题共用。
const TITLE_MAX_RUNES = 15;

export const truncateTitle = (title: string): string => {
  const runes = Array.from(title.replace(/\s+/g, ' ').trim());
  if (runes.length <= TITLE_MAX_RUNES) return runes.join('');
  return `${runes.slice(0, TITLE_MAX_RUNES).join('')}…`;
};

export const readerTitle = (filter: ReaderFilter, sources: Source[], folders: Folder[]): string => {
  if (filter.type === 'source') return sources.find((source) => source.id === filter.sourceId)?.name ?? '订阅源';
  if (filter.type === 'folder') return folders.find((folder) => folder.id === filter.folderId)?.name ?? '文件夹';
  if (filter.type === 'unread') return '未读';
  if (filter.type === 'starred') return '收藏';
  if (filter.type === 'later') return '稍后读';
  if (filter.type === 'notes') return '笔记';
  if (filter.type === 'read') return '已读';
  return '全部';
};

export const readerEyebrow = (filter: ReaderFilter): string => {
  if (filter.type === 'source') return '订阅源';
  if (filter.type === 'folder') return '文件夹';
  return '阅读';
};
