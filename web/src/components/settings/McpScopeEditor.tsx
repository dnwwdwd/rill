import { useState } from 'react';
import { Icon } from '@/components/ui';
import { cx } from '@/utils/cx';
import { MCP_SCOPE_GROUPS, isGroupGranted, isToolGranted } from './mcpScopes';

// REQ-052：MCP Token 权限编辑器。三个权限组开关，每组可展开勾选组内具体
// 工具；组未勾选时单独勾选工具 = 仅授予该工具；一个都不勾 = 全部权限。
interface McpScopeEditorProps {
  value: string[];
  onChange: (value: string[]) => void;
}

export const McpScopeEditor = ({ value, onChange }: McpScopeEditorProps) => {
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  const toggleGroup = (groupKey: string, toolNames: string[], checked: boolean) => {
    const rest = value.filter((scope) => scope !== groupKey && !toolNames.includes(scope));
    onChange(checked ? [...rest, groupKey] : rest);
  };

  const toggleTool = (toolName: string, checked: boolean) => {
    if (checked) {
      onChange([...new Set([...value, toolName])]);
    } else {
      onChange(value.filter((scope) => scope !== toolName));
    }
  };

  return (
    <div className="st-scopes">
      {value.length === 0 ? (
        <p className="st-scopes-hint">未选择任何权限，令牌将拥有全部权限。</p>
      ) : null}
      {MCP_SCOPE_GROUPS.map((group) => {
        const granted = isGroupGranted(value, group.key);
        const open = expanded[group.key] ?? false;
        const toolNames = group.tools.map((tool) => tool.name);
        return (
          <div key={group.key} className={cx('st-scope-group', open && 'is-open')}>
            <div className="st-scope-head">
              <label className="st-scope-name">
                <input
                  type="checkbox"
                  checked={granted}
                  onChange={(event) => toggleGroup(group.key, toolNames, event.target.checked)}
                  aria-label={`${group.label}权限（组内全部工具）`}
                />
                <span>{group.label}</span>
                <span className="st-dim">{group.tools.length} 项工具</span>
              </label>
              <button
                type="button"
                className="st-scope-toggle"
                aria-label={`展开${group.label}工具列表`}
                aria-expanded={open}
                onClick={() => setExpanded((state) => ({ ...state, [group.key]: !open }))}
              >
                <Icon name={open ? 'chevron-down' : 'chevron-right'} size={14} />
              </button>
            </div>
            {open ? (
              <ul className="st-scope-tools">
                {group.tools.map((tool) => (
                  <li key={tool.name}>
                    <label className="st-scope-tool">
                      <input
                        type="checkbox"
                        checked={isToolGranted(value, group.key, tool.name)}
                        onChange={(event) => toggleTool(tool.name, event.target.checked)}
                        aria-label={`${tool.label}（${tool.name}）`}
                      />
                      <span>{tool.label}</span>
                      <code>{tool.name}</code>
                    </label>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
        );
      })}
    </div>
  );
};
