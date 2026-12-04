import type { ComponentType } from 'react';
import type { IconProps as ReiconProps } from 'reicon-react/createIcon';
import Activity from 'reicon-react/icons/Activity';
import AlertCircle from 'reicon-react/icons/AlertCircle';
import AlertTriangle from 'reicon-react/icons/AlertTriangle';
import ArrowLeft from 'reicon-react/icons/ArrowLeft';
import ArrowRight from 'reicon-react/icons/ArrowRight';
import ArrowSwapHorizontal from 'reicon-react/icons/ArrowSwapHorizontal';
import ArrowUp from 'reicon-react/icons/ArrowUp';
import ArrowUpRight from 'reicon-react/icons/ArrowUpRight';
import AtSign from 'reicon-react/icons/AtSign';
import Bell from 'reicon-react/icons/Bell';
import Bolt from 'reicon-react/icons/Bolt';
import BoltLightning from 'reicon-react/icons/BoltLightning';
import BookOpen from 'reicon-react/icons/BookOpen';
import Bookmark from 'reicon-react/icons/Bookmark';
import BoxArchive from 'reicon-react/icons/BoxArchive';
import Calendar from 'reicon-react/icons/Calendar';
import ChartBar from 'reicon-react/icons/ChartBar';
import Check from 'reicon-react/icons/Check';
import CheckCircle from 'reicon-react/icons/CheckCircle';
import ChevronDown from 'reicon-react/icons/ChevronDown';
import ChevronLeft from 'reicon-react/icons/ChevronLeft';
import ChevronRight from 'reicon-react/icons/ChevronRight';
import Clock from 'reicon-react/icons/Clock';
import Command from 'reicon-react/icons/Command';
import Copy from 'reicon-react/icons/Copy';
import Cpu from 'reicon-react/icons/Cpu';
import Database from 'reicon-react/icons/Database';
import Download from 'reicon-react/icons/Download';
import Edit from 'reicon-react/icons/Edit';
import Envelope from 'reicon-react/icons/Envelope';
import Export from 'reicon-react/icons/Export';
import Eye from 'reicon-react/icons/Eye';
import EyeOff from 'reicon-react/icons/EyeOff';
import Feed from 'reicon-react/icons/Feed';
import FileText from 'reicon-react/icons/FileText';
import Filter from 'reicon-react/icons/Filter';
import Folder from 'reicon-react/icons/Folder';
import Inbox from 'reicon-react/icons/Inbox';
import InboxUnread from 'reicon-react/icons/InboxUnread';
import InfoCircle from 'reicon-react/icons/InfoCircle';
import Key from 'reicon-react/icons/Key';
import Language from 'reicon-react/icons/Language';
import Layers from 'reicon-react/icons/Layers';
import Link from 'reicon-react/icons/Link';
import List from 'reicon-react/icons/List';
import Lock from 'reicon-react/icons/Lock';
import Logout from 'reicon-react/icons/Logout';
import Maximize from 'reicon-react/icons/Maximize';
import Menu from 'reicon-react/icons/Menu';
import MessageCircle from 'reicon-react/icons/MessageCircle';
import Minimize from 'reicon-react/icons/Minimize';
import Moon from 'reicon-react/icons/Moon';
import More from 'reicon-react/icons/More';
import Palette from 'reicon-react/icons/Palette';
import Pause from 'reicon-react/icons/Pause';
import Pin from 'reicon-react/icons/Pin';
import Play from 'reicon-react/icons/Play';
import Plug2 from 'reicon-react/icons/Plug2';
import Plus from 'reicon-react/icons/Plus';
import Qr from 'reicon-react/icons/Qr';
import Refresh from 'reicon-react/icons/Refresh';
import Search from 'reicon-react/icons/Search';
import SearchZoomIn from 'reicon-react/icons/SearchZoomIn';
import SearchZoomOut from 'reicon-react/icons/SearchZoomOut';
import Server from 'reicon-react/icons/Server';
import Settings from 'reicon-react/icons/Settings';
import Shield from 'reicon-react/icons/Shield';
import ShieldCheck from 'reicon-react/icons/ShieldCheck';
import SidebarLeft from 'reicon-react/icons/SidebarLeft';
import Sliders from 'reicon-react/icons/Sliders';
import Sparkles from 'reicon-react/icons/Sparkles';
import Star from 'reicon-react/icons/Star';
import Sun from 'reicon-react/icons/Sun';
import Text from 'reicon-react/icons/Text';
import Trash from 'reicon-react/icons/Trash';
import Upload from 'reicon-react/icons/Upload';
import X from 'reicon-react/icons/X';
import { cx } from '@/utils/cx';

export type IconName =
  | 'inbox' | 'unread' | 'star' | 'read' | 'search' | 'sliders' | 'settings' | 'plus'
  | 'chevron-down' | 'chevron-right' | 'chevron-left' | 'arrow-left' | 'arrow-up'
  | 'arrow-up-right' | 'refresh' | 'rss' | 'check' | 'x' | 'more'
  | 'sun' | 'moon' | 'menu' | 'sparkles' | 'translate' | 'copy' | 'link'
  | 'alert-triangle' | 'alert-circle' | 'check-circle' | 'clock' | 'folder'
  | 'shield' | 'database' | 'lock' | 'logout' | 'key' | 'external'
  | 'pause' | 'play' | 'trash' | 'download' | 'upload' | 'filter'
  | 'calendar' | 'qr' | 'server' | 'eye' | 'eye-off' | 'command'
  | 'languages' | 'bot'
  | 'list' | 'type' | 'width' | 'height' | 'panel' | 'bell' | 'mail'
  | 'info' | 'focus' | 'minimize' | 'activity' | 'bar-chart' | 'at-sign' | 'message-circle'
  | 'layers' | 'zap' | 'arrow-right' | 'palette' | 'bookmark' | 'pin' | 'pencil' | 'file-text'
  | 'zoom-in' | 'zoom-out'
  | 'settings-sources' | 'settings-reading' | 'settings-ai'
  | 'settings-automation' | 'settings-mcp'
  | 'settings-wechat' | 'settings-backup' | 'settings-security';

const REICON_MAP: Record<IconName, ComponentType<ReiconProps>> = {
  inbox: Inbox,
  unread: InboxUnread,
  star: Star,
  read: CheckCircle,
  search: Search,
  sliders: Sliders,
  settings: Settings,
  plus: Plus,
  'chevron-down': ChevronDown,
  'chevron-right': ChevronRight,
  'chevron-left': ChevronLeft,
  'arrow-left': ArrowLeft,
  'arrow-up': ArrowUp,
  'arrow-up-right': ArrowUpRight,
  refresh: Refresh,
  rss: Feed,
  check: Check,
  x: X,
  more: More,
  sun: Sun,
  moon: Moon,
  menu: Menu,
  sparkles: Sparkles,
  translate: Language,
  copy: Copy,
  link: Link,
  'alert-triangle': AlertTriangle,
  'alert-circle': AlertCircle,
  'check-circle': CheckCircle,
  clock: Clock,
  folder: Folder,
  shield: Shield,
  database: Database,
  lock: Lock,
  logout: Logout,
  key: Key,
  external: Export,
  pause: Pause,
  play: Play,
  trash: Trash,
  download: Download,
  upload: Upload,
  filter: Filter,
  calendar: Calendar,
  qr: Qr,
  server: Server,
  eye: Eye,
  'eye-off': EyeOff,
  command: Command,
  languages: Language,
  bot: Cpu,
  list: List,
  type: Text,
  width: ArrowSwapHorizontal,
  height: Maximize,
  panel: SidebarLeft,
  bell: Bell,
  mail: Envelope,
  info: InfoCircle,
  focus: Maximize,
  minimize: Minimize,
  activity: Activity,
  'bar-chart': ChartBar,
  'at-sign': AtSign,
  'message-circle': MessageCircle,
  layers: Layers,
  zap: Bolt,
  'arrow-right': ArrowRight,
  palette: Palette,
  bookmark: Bookmark,
  pin: Pin,
  pencil: Edit,
  'file-text': FileText,
  'zoom-in': SearchZoomIn,
  'zoom-out': SearchZoomOut,
  'settings-sources': Feed,
  'settings-reading': BookOpen,
  'settings-ai': Sparkles,
  'settings-automation': BoltLightning,
  'settings-mcp': Plug2,
  'settings-wechat': MessageCircle,
  'settings-backup': BoxArchive,
  'settings-security': ShieldCheck,
};

interface IconProps {
  name: IconName;
  size?: number;
  filled?: boolean;
  className?: string;
}

export const Icon = ({ name, filled = false, className = '' }: IconProps) => {
  const IconComp = REICON_MAP[name] ?? InfoCircle;
  return (
    <span className={cx('reicon-frame icon', className)} aria-hidden="true">
      <IconComp
        size={18}
        strokeWidth={1.5}
        weight={filled ? 'Filled' : 'Outline'}
        className="reicon-svg"
        aria-hidden="true"
        focusable={false}
      />
    </span>
  );
};

export const Wordmark = ({ small = false }: { small?: boolean }) => (
  <span className={`wordmark ${small ? 'small' : ''}`} aria-label="Rill">
    <span className="wordmark-text">Rill</span>
    <img className="wordmark-mark" src="/icon.png?v=3" alt="" aria-hidden="true" />
  </span>
);
