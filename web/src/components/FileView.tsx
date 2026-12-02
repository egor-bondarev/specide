import { Suspense, lazy, useState } from "react";
import type { FileContent } from "../api/client";
import { splitFrontmatter } from "../markdown/frontmatter";
import type { LinkTarget } from "../markdown/links";
import { Icon } from "./Icon";

// Milkdown is most of the bundle; load it only when the visual mode is shown.
const VisualView = lazy(() => import("./VisualView").then((m) => ({ default: m.VisualView })));

type Mode = "visual" | "markdown";

type Props = {
  path: string | null;
  file: FileContent | undefined;
  loading: boolean;
  error: string | null;
  onLink: (target: LinkTarget) => void;
};

export function FileView({ path, file, loading, error, onLink }: Props) {
  const [mode, setMode] = useState<Mode>("visual");

  if (!path) {
    return (
      <div className="empty">
        <Icon name="files" size={28} />
        <p>Выберите файл в дереве слева.</p>
      </div>
    );
  }
  const name = path.split("/").pop();

  return (
    <div className="fileview">
      <div className="tabs">
        <div className="tab active" title={path}>
          <Icon name="file" size={15} />
          {name}
        </div>
      </div>
      <div className="modebar">
        <div className="segs" role="group" aria-label="Режим">
          {(
            [
              ["visual", "Визуальный"],
              ["markdown", "Markdown"],
            ] as const
          ).map(([m, label]) => (
            <button key={m} className="seg" aria-pressed={mode === m} onClick={() => setMode(m)}>
              {label}
            </button>
          ))}
        </div>
        {file && (
          <span className="commit" title={`Коммит ${file.commit}`}>
            {file.commit.slice(0, 7)}
          </span>
        )}
      </div>
      <div className="content">
        {loading && <p className="status">Загрузка…</p>}
        {error && (
          <p className="status error" role="alert">
            {error}
          </p>
        )}
        {file && !loading && (mode === "visual" ? <Visual file={file} onLink={onLink} /> : <Source file={file} />)}
      </div>
    </div>
  );
}

function Visual({ file, onLink }: { file: FileContent; onLink: (target: LinkTarget) => void }) {
  const { frontmatter, body } = splitFrontmatter(file.content);
  return (
    <div className="page">
      {frontmatter && <Properties frontmatter={frontmatter} />}
      <Suspense fallback={<p className="status">Загрузка редактора…</p>}>
        <VisualView markdown={body} path={file.path} onLink={onLink} />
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

function Source({ file }: { file: FileContent }) {
  const lines = file.content.replace(/\n$/, "").split("\n");
  return (
    <>
      <p className="hint">Это исходник файла: именно он лежит в git.</p>
      <ol className="source" aria-label={`Исходник ${file.path.split("/").pop()}`}>
        {lines.map((line, i) => (
          <li key={i}>
            <code>{line || " "}</code>
          </li>
        ))}
      </ol>
    </>
  );
}
