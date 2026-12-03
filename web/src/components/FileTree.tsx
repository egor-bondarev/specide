import { useState } from "react";
import type { TreeNode } from "../tree";
import { Icon } from "./Icon";

type Props = {
  nodes: TreeNode[];
  activePath: string | null;
  /** Paths with uncommitted changes. */
  modified?: Set<string>;
  onOpen: (path: string) => void;
};

/** FileTree shows folders open by default; a click on a folder collapses it. */
export function FileTree({ nodes, activePath, modified, onOpen }: Props) {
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
          <li key={node.path}>
            <button className="row folder" style={indent} aria-expanded={isOpen} onClick={() => toggle(node.path)}>
              <span className={`twist ${isOpen ? "open" : ""}`}>
                <Icon name="chevronRight" size={14} />
              </span>
              <Icon name="folder" size={16} />
              <span className="row-name">{node.name}</span>
            </button>
            {isOpen && <ul>{render(node.children, level + 1)}</ul>}
          </li>
        );
      }
      const active = node.path === activePath;
      return (
        <li key={node.path}>
          <button
            aria-current={active ? "page" : undefined}
            className={`row file ${active ? "active" : ""}`}
            style={{ paddingLeft: 30 + level * 16 }}
            title={node.path}
            onClick={() => onOpen(node.path)}
          >
            <Icon name="file" size={16} />
            <span className="row-name">{node.name}</span>
            {modified?.has(node.path) && (
              <>
                <span className="changed" aria-hidden="true" />
                <span className="sr-only">, изменён</span>
              </>
            )}
          </button>
        </li>
      );
    });

  return (
    <ul className="tree" aria-label="Файлы">
      {render(nodes, 0)}
    </ul>
  );
}
