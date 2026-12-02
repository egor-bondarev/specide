import { useEffect, useRef, useState } from "react";
import type { BranchList, User } from "../api/client";
import { Icon } from "./Icon";

type Props = {
  branches: BranchList | undefined;
  branch: string | null;
  onBranch: (name: string) => void;
  user: User;
  onLogout: () => Promise<void>;
};

const roleLabel: Record<User["role"], string> = { editor: "редактор", viewer: "читатель" };

export function TopBar({ branches, branch, onBranch, user, onLogout }: Props) {
  const [leaving, setLeaving] = useState(false);
  const [open, setOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (!menuRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);

  return (
    <header className="topbar">
      <div className="brand">
        <Icon name="book" />
        <span>Spec IDE</span>
      </div>
      <span className="sep">/</span>
      <div className="menu-anchor" ref={menuRef}>
        <button
          className="btn"
          aria-haspopup="listbox"
          aria-expanded={open}
          disabled={!branches}
          onClick={() => setOpen((v) => !v)}
        >
          <Icon name="branch" />
          <span className="branch-name">{branch ?? "…"}</span>
          <Icon name="chevron" />
        </button>
        {open && branches && (
          <div className="menu" role="listbox" aria-label="Ветки">
            <div className="menu-title">Ветки</div>
            {branches.branches.map((b) => (
              <button
                key={b.name}
                role="option"
                aria-selected={b.name === branch}
                className="mi"
                onClick={() => {
                  setOpen(false);
                  onBranch(b.name);
                }}
              >
                <span className="check">{b.name === branch ? <Icon name="check" /> : null}</span>
                <span className="mi-name">{b.name}</span>
                {b.name === branches.defaultBranch && <span className="mi-hint">основная</span>}
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="spacer" />
      <span className="chip ok" title="Редактирование появится в версии 0.4">
        <Icon name="eye" />
        Только чтение
      </span>
      <div className="user" title={user.email}>
        <span>{user.name}</span>
        <span className="user-role">{roleLabel[user.role]}</span>
      </div>
      <button
        className="btn"
        disabled={leaving}
        onClick={() => {
          setLeaving(true);
          onLogout().catch(() => setLeaving(false));
        }}
      >
        Выйти
      </button>
    </header>
  );
}
