import { Suspense, lazy, useEffect, useRef, useState } from "react";
import { errorText, type FileContent } from "../api/client";
import { splitFrontmatter } from "../markdown/frontmatter";
import type { LinkTarget } from "../markdown/links";
import { preserveSource } from "../markdown/preserve";
import { diffLines } from "../markdown/diff";
import { Icon } from "./Icon";

// Milkdown is most of the bundle; load it only when the visual mode is shown.
const VisualView = lazy(() => import("./VisualView").then((m) => ({ default: m.VisualView })));

export type Mode = "visual" | "markdown" | "changes";

/** Edit is how an editable file is saved and restored; null means read-only. */
export type Edit = {
  /** The file has saved changes that are not committed yet. */
  modified: boolean;
  save: (content: string, baseBlob: string) => Promise<FileContent>;
  restore: () => Promise<FileContent>;
};

type Props = {
  path: string | null;
  file: FileContent | undefined;
  loading: boolean;
  error: string | null;
  onLink: (target: LinkTarget) => void;
  edit: Edit | null;
  onDirty: (dirty: boolean) => void;
  mode: Mode;
  onMode: (mode: Mode) => void;
  /** The file in the last commit, for the "changes" mode. */
  base: { file: FileContent | undefined; error: string | null };
};

export function FileView({ path, file, loading, error, onLink, edit, onDirty, mode, onMode, base }: Props) {
  // The draft remembers its path, so opening another file never shows it.
  const [draft, setDraft] = useState<{ path: string; text: string } | null>(null);
  const [busy, setBusy] = useState<"save" | "restore" | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  // Bumped by restore: the visual editor reloads the restored text.
  const [version, setVersion] = useState(0);
  // The visual editor reports edits with a delay; save reads its text directly.
  const flushRef = useRef<(() => string) | null>(null);

  const text = draft && draft.path === path ? draft.text : file?.content;
  const dirty = file !== undefined && text !== file.content;

  useEffect(() => onDirty(dirty), [dirty, onDirty]);
  // Leaving a file drops its draft: the analyst has already agreed to lose it.
  useEffect(() => {
    setDraft(null);
    setActionError(null);
  }, [path]);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const save = async () => {
    const latest = flushRef.current?.() ?? text;
    if (!edit || !file || busy || latest === undefined || latest === file.content) return;
    setBusy("save");
    setActionError(null);
    try {
      await edit.save(latest, file.blob);
      // Typing during the save keeps the newer draft.
      setDraft((d) => (d && d.text === latest ? null : d));
    } catch (e) {
      setActionError(errorText(e));
    } finally {
      setBusy(null);
    }
  };
  const saveRef = useRef(save);
  saveRef.current = save;

  useEffect(() => {
    if (!edit) return;
    const onKey = (e: KeyboardEvent) => {
      // code, not key: with a Russian layout key is "ы".
      if ((e.ctrlKey || e.metaKey) && e.code === "KeyS") {
        e.preventDefault();
        void saveRef.current();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [edit]);

  if (!path) {
    return (
      <div className="empty">
        <Icon name="files" size={28} />
        <p>Выберите файл в дереве слева.</p>
      </div>
    );
  }
  const name = path.split("/").pop();

  const restore = async () => {
    if (!edit || busy) return;
    if (!window.confirm(`Откатить правки в «${name}»? Файл вернётся к последнему коммиту, сохранённые и несохранённые правки пропадут.`)) return;
    setBusy("restore");
    setActionError(null);
    try {
      await edit.restore();
      setDraft(null);
      setVersion((v) => v + 1);
    } catch (e) {
      setActionError(errorText(e));
    } finally {
      setBusy(null);
    }
  };

  const state = busy === "save" ? "Сохранение…" : dirty ? "Есть несохранённые правки" : edit?.modified ? "Сохранено, ещё не в коммите" : null;
  const shown = file && text !== undefined ? { ...file, content: text } : undefined;
  const change = edit ? (next: string) => setDraft({ path, text: next }) : undefined;

  return (
    <div className="fileview">
      <h1 className="file-title" title={path}>
        <Icon name="file" size={15} />
        {name}
      </h1>
      <div className="modebar">
        <div className="segs" role="group" aria-label="Режим">
          {(
            [
              ["visual", "Визуальный"],
              ["markdown", "Markdown"],
              ...(edit ? ([["changes", "Сравнение"]] as const) : []),
            ] as const
          ).map(([m, label]) => (
            <button key={m} className="seg" aria-pressed={mode === m} onClick={() => onMode(m)}>
              {label}
            </button>
          ))}
        </div>
        <div className="file-actions">
          {edit && state && <span className="save-state">{state}</span>}
          {file && (
            <span className="commit" title={`Коммит ${file.commit}`}>
              {file.commit.slice(0, 7)}
            </span>
          )}
          {edit && file && (
            <>
              <button className="btn" disabled={busy !== null || !(dirty || edit.modified)} onClick={() => void restore()}>
                Откатить
              </button>
              <button
                className="btn primary"
                disabled={busy !== null || !dirty}
                title="Ctrl+S или ⌘S"
                aria-keyshortcuts="Control+S Meta+S"
                onClick={() => void save()}
              >
                Сохранить
              </button>
            </>
          )}
        </div>
      </div>
      {actionError && (
        <p className="status error action-error" role="alert">
          {actionError}
        </p>
      )}
      <div className="content">
        {loading && <p className="status">Загрузка…</p>}
        {error && (
          <p className="status error" role="alert">
            {error}
          </p>
        )}
        {shown &&
          !loading &&
          (mode === "changes" && edit && file ? (
            <Changes file={file} base={base} dirty={dirty} />
          ) : mode === "visual" ? (
            <Visual key={`${path}:${version}`} file={shown} onLink={onLink} onChange={change} flushRef={flushRef} />
          ) : (
            <Source file={shown} onChange={change} />
          ))}
      </div>
    </div>
  );
}

type VisualProps = {
  file: FileContent;
  onLink: (target: LinkTarget) => void;
  onChange?: (text: string) => void;
  flushRef: React.RefObject<(() => string) | null>;
};

function Visual({ file, onLink, onChange, flushRef }: VisualProps) {
  // The editor owns the document after it loads: it gets the text once, and edits flow out through onChange.
  const [initial] = useState(() => splitFrontmatter(file.content));
  const { frontmatter, body } = initial;
  // Blocks the analyst did not touch keep their original source, so the diff shows only real edits.
  const toFile = (md: string) => frontmatter + preserveSource(body, md);
  const change = onChange && ((md: string) => onChange(toFile(md)));
  const readRef = useRef<(() => string) | null>(null);
  useEffect(() => {
    flushRef.current = () => (readRef.current ? toFile(readRef.current()) : file.content);
    return () => {
      flushRef.current = null;
    };
  });
  return (
    <div className="page">
      {frontmatter && <Properties frontmatter={frontmatter} />}
      <Suspense fallback={<p className="status">Загрузка редактора…</p>}>
        <VisualView markdown={body} path={file.path} onLink={onLink} onChange={change} readRef={readRef} />
      </Suspense>
    </div>
  );
}

/** Properties shows frontmatter as is: Spec IDE never parses or rewrites it (ADR 0005). */
function Properties({ frontmatter }: { frontmatter: string }) {
  const yaml = frontmatter.replace(/^---\r?\n/, "").replace(/\r?\n---[ \t]*(\r?\n)?$/, "");
  return (
    <details className="props">
      <summary>Свойства документа</summary>
      <pre>{yaml}</pre>
      <p className="props-hint">Свойства правятся в режиме Markdown.</p>
    </details>
  );
}

function Changes({ file, base, dirty }: { file: FileContent; base: Props["base"]; dirty: boolean }) {
  if (base.error) return <p className="status error" role="alert">{base.error}</p>;
  if (!base.file) return <p className="status">Загрузка…</p>;
  const hunks = diffLines(base.file.content, file.content);
  return (
    <>
      <p className="hint">
        {dirty
          ? "Сравнение с последним коммитом по сохранённой версии: несохранённых правок здесь нет."
          : "Сравнение с последним коммитом."}
      </p>
      {hunks.length === 0 ? (
        <p className="status">С последнего коммита файл не менялся.</p>
      ) : (
        <div className="diff" aria-label={`Изменения в ${file.path.split("/").pop()}`}>
          {hunks.map((hunk, i) => (
            <ol className="hunk" key={i}>
              {hunk.map((line, k) => (
                <li key={k} className={`dl ${line.kind}`}>
                  <span className="ln">{line.kind !== "add" ? line.oldNo : ""}</span>
                  <span className="ln">{line.kind !== "del" ? line.newNo : ""}</span>
                  <span className="sign" aria-hidden="true">
                    {line.kind === "add" ? "+" : line.kind === "del" ? "−" : ""}
                  </span>
                  {line.kind !== "same" && <span className="sr-only">{line.kind === "add" ? "добавлено: " : "удалено: "}</span>}
                  <code>{line.text || " "}</code>
                </li>
              ))}
            </ol>
          ))}
        </div>
      )}
    </>
  );
}

function Source({ file, onChange }: { file: FileContent; onChange?: (text: string) => void }) {
  const label = `Исходник ${file.path.split("/").pop()}`;
  if (onChange) {
    return (
      <>
        <p className="hint">Это исходник файла: именно он лежит в git.</p>
        <textarea
          className="source-edit"
          aria-label={label}
          spellCheck={false}
          value={file.content}
          onChange={(e) => onChange(e.target.value)}
        />
      </>
    );
  }
  const lines = file.content.replace(/\n$/, "").split("\n");
  return (
    <>
      <p className="hint">Это исходник файла: именно он лежит в git.</p>
      <ol className="source" aria-label={label}>
        {lines.map((line, i) => (
          <li key={i}>
            <code>{line || " "}</code>
          </li>
        ))}
      </ol>
    </>
  );
}
