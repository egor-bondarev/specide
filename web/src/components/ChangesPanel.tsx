import { useState } from "react";
import { ApiRequestError, errorText, type Status } from "../api/client";
import { Icon } from "./Icon";

type Props = {
  status: Status | undefined;
  error: string | null;
  activePath: string | null;
  /** The open file has edits that are not saved yet. */
  dirty: boolean;
  onOpen: (path: string) => void;
  onCommit: (message: string, files: { path: string; blob: string }[]) => Promise<string>;
  onPush: () => Promise<void>;
  onPull: () => Promise<void>;
  /** Why the last fetch failed: the counts may be old. */
  fetchError: string | null;
};

const stateLabel = { modified: "изменён", added: "новый", deleted: "удалён" } as const;

/** ChangesPanel lists uncommitted files of the editor's clone and commits the checked ones. */
export function ChangesPanel({ status, error, activePath, dirty, onOpen, onCommit, onPush, onPull, fetchError }: Props) {
  // Unchecked, not checked: a file saved later is in the next commit by default.
  const [skipped, setSkipped] = useState<Set<string>>(new Set());
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);

  if (error) return <p className="status error" role="alert">{error}</p>;
  if (!status) return <p className="status">Загрузка…</p>;

  const selected = status.files.filter((f) => !skipped.has(f.path));
  const toggle = (path: string) =>
    setSkipped((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });

  const commit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setResult(null);
    try {
      const sha = await onCommit(
        message,
        selected.map((f) => ({ path: f.path, blob: f.blob ?? "" })),
      );
      setMessage("");
      setSkipped(new Set());
      setResult({ ok: true, text: `Коммит ${sha.slice(0, 7)} создан в ветке ${status.branch}.` });
    } catch (err) {
      const changed = err instanceof ApiRequestError && err.body.code === "FILE_CHANGED";
      setResult({
        ok: false,
        text: changed ? "Файлы изменились, пока готовился коммит. Список обновлён: проверьте его и сделайте коммит снова." : errorText(err),
      });
    } finally {
      setBusy(false);
    }
  };

  const sync = async (action: () => Promise<void>, done: string) => {
    setBusy(true);
    setResult(null);
    try {
      await action();
      setResult({ ok: true, text: done });
    } catch (err) {
      setResult({ ok: false, text: errorText(err) });
    } finally {
      setBusy(false);
    }
  };
  const published = status.upstream !== undefined;

  return (
    <div className="changes">
      <p className="changes-branch">
        <Icon name="branch" size={14} />
        {status.branch}
      </p>
      <div className="sync">
        <p className="sync-counts">
          {published ? `Не отправлено: ${status.ahead}. Можно получить: ${status.behind}.` : "Ветки ещё нет на сервере."}
        </p>
        <div className="sync-actions">
          <button
            className="btn"
            disabled={busy || !published || status.behind === 0}
            onClick={() => void sync(onPull, "Изменения коллег получены.")}
          >
            Получить
          </button>
          <button
            className="btn"
            disabled={busy || (published && status.ahead === 0)}
            onClick={() => void sync(onPush, `Ветка ${status.branch} отправлена.`)}
          >
            Отправить
          </button>
        </div>
        {fetchError && <p className="hint">Числа могут быть устаревшими: {fetchError}</p>}
      </div>
      {status.files.length === 0 ? (
        <p className="status">Изменений нет. Сохранённые правки появятся здесь.</p>
      ) : (
        <ul className="change-list" aria-label="Изменённые файлы">
          {status.files.map((f) => (
            <li key={f.path} className={`change ${f.path === activePath ? "active" : ""}`}>
              <input
                type="checkbox"
                checked={!skipped.has(f.path)}
                onChange={() => toggle(f.path)}
                aria-label={`Включить ${f.path} в коммит`}
              />
              <button className="change-name" title={f.path} onClick={() => onOpen(f.path)}>
                <span className="row-name">{f.path}</span>
                <span className="change-state">{stateLabel[f.state]}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {result && (
        <p className={`status ${result.ok ? "" : "error"}`} role={result.ok ? "status" : "alert"}>
          {result.text}
        </p>
      )}
      {status.files.length > 0 && (
        <form className="commit-form" onSubmit={(e) => void commit(e)}>
          <label htmlFor="commit-message">Сообщение коммита</label>
          <textarea
            id="commit-message"
            rows={3}
            value={message}
            onChange={(e) => setMessage(e.target.value)}
            placeholder="Что изменилось и зачем"
          />
          {dirty && <p className="hint">В открытом файле есть несохранённые правки: в коммит попадёт сохранённая версия.</p>}
          <button className="btn primary" type="submit" disabled={busy || selected.length === 0 || message.trim() === ""}>
            {busy ? "Коммит…" : `Сделать коммит (${selected.length})`}
          </button>
        </form>
      )}
    </div>
  );
}
