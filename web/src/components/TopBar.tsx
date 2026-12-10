import { useEffect, useRef, useState } from "react";
import { errorText, type BranchList, type User } from "../api/client";
import { Icon } from "./Icon";

type Props = {
  branches: BranchList | undefined;
  branch: string | null;
  /** Opens a branch; for an editor it switches the clone, which may fail. */
  onBranch: (name: string) => void | Promise<void>;
  /** Creates a branch from the current one; only an editor gets it. */
  onCreateBranch?: (name: string) => Promise<void>;
  /** Why files cannot be edited here, or null when they can. */
  readOnlyReason: string | null;
  user: User;
  onLogout: () => Promise<void>;
};

const roleLabel: Record<User["role"], string> = { editor: "редактор", viewer: "читатель" };

export function TopBar({ branches, branch, onBranch, onCreateBranch, readOnlyReason, user, onLogout }: Props) {
  const [leaving, setLeaving] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const [busy, setBusy] = useState(false);
  const [menuError, setMenuError] = useState<string | null>(null);
  const [newName, setNewName] = useState("");

  const toggle = () => {
    setMenuError(null);
    setNewName("");
    setOpen((v) => !v);
  };
  // The menu stays open until the branch opens, so a refusal is shown next to the list.
  const run = async (action: () => void | Promise<void>) => {
    setBusy(true);
    setMenuError(null);
    try {
      await action();
      setOpen(false);
      // The menu unmounts with the focused control; keep keyboard users on the trigger.
      triggerRef.current?.focus();
    } catch (e) {
      setMenuError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (!menuRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setOpen(false);
      triggerRef.current?.focus();
    };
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
          ref={triggerRef}
          className="btn"
          aria-expanded={open}
          aria-controls="branch-menu"
          disabled={!branches}
          onClick={toggle}
        >
          <Icon name="branch" />
          <span className="branch-name">{branch ?? "…"}</span>
          <Icon name="chevron" />
        </button>
        {open && branches && (
          <div className="menu" id="branch-menu">
            <div className="menu-title">Ветки</div>
            {branches.branches.map((b) => (
              <button
                key={b.name}
                aria-current={b.name === branch ? "true" : undefined}
                className="mi"
                disabled={busy}
                onClick={() => void run(() => onBranch(b.name))}
              >
                <span className="check">{b.name === branch ? <Icon name="check" /> : null}</span>
                <span className="mi-name">{b.name}</span>
                {b.name === branches.defaultBranch && <span className="mi-hint">основная</span>}
              </button>
            ))}
            {menuError && (
              <p className="menu-error" role="alert">
                {menuError}
              </p>
            )}
            {onCreateBranch && (
              <form
                className="new-branch"
                onSubmit={(e) => {
                  e.preventDefault();
                  void run(() => onCreateBranch(newName.trim()));
                }}
              >
                <label htmlFor="new-branch">Новая ветка от {branch}</label>
                <div className="new-branch-row">
                  <input
                    id="new-branch"
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    placeholder="refund-limits"
                    autoComplete="off"
                    spellCheck={false}
                  />
                  <button className="btn" type="submit" disabled={busy || newName.trim() === ""}>
                    Создать
                  </button>
                </div>
              </form>
            )}
          </div>
        )}
      </div>
      <div className="spacer" />
      {readOnlyReason && (
        <span className="chip ok" title={readOnlyReason}>
          <Icon name="eye" />
          Только чтение
        </span>
      )}
      <div className="user" title={user.email}>
        <span>{user.name}</span>
        <span className="user-role">{roleLabel[user.role]}</span>
      </div>
      {logoutError && (
        <p className="logout-error" role="alert">
          Не удалось выйти. {logoutError}
        </p>
      )}
      <button
        className="btn"
        disabled={leaving}
        onClick={() => {
          setLeaving(true);
          setLogoutError(null);
          onLogout().catch((e: unknown) => {
            setLeaving(false);
            setLogoutError(errorText(e));
          });
        }}
      >
        Выйти
      </button>
    </header>
  );
}
