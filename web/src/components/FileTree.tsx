import { useState } from "react";
import type { TreeNode } from "../tree";
import { Icon } from "./Icon";

type Props = {
  nodes: TreeNode[];
  activePath: string | null;
  onOpen: (path: string) => void;
};

/** FileTree shows folders open by default; a click on a folder collapses it. */
export function FileTree({ nodes, activePath, onOpen }: Props) {
  const [closed, setClosed] = useState<Set<string>>(new Set());
  const toggle = (path: string) =>
    setClosed((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });

  const render = (list: TreeNode[], level: number) =>
    list.map((node) => {
      const indent = { paddingLeft: 8 + level * 16 };
      if (node.kind === "folder") {
        const isOpen = !closed.has(node.path);
        return (
          <li key={node.path} role="treeitem" aria-expanded={isOpen}>
            <button className="row folder" style={indent} onClick={() => toggle(node.path)}>
              <span className={`twist ${isOpen ? "open" : ""}`}>
                <Icon name="chevronRight" size={14} />
              </span>
              <Icon name="folder" size={16} />
              <span className="row-name">{node.name}</span>
            </button>
            {isOpen && <ul role="group">{render(node.children, level + 1)}</ul>}
          </li>
        );
      }
      const active = node.path === activePath;
      return (
        <li key={node.path} role="treeitem" aria-selected={active}>
          <button
            className={`row file ${active ? "active" : ""}`}
            style={{ paddingLeft: 30 + level * 16 }}
            title={node.path}
            onClick={() => onOpen(node.path)}
          >
            <Icon name="file" size={16} />
            <span className="row-name">{node.name}</span>
          </button>
        </li>
      );
    });

  return (
    <ul className="tree" role="tree" aria-label="Файлы">
      {render(nodes, 0)}
    </ul>
  );
}
