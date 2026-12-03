import { useEffect, useRef, useState } from "react";
import { Editor, defaultValueCtx, editorViewOptionsCtx, rootCtx } from "@milkdown/kit/core";
import { commonmark } from "@milkdown/kit/preset/commonmark";
import { gfm } from "@milkdown/kit/preset/gfm";
import { listener, listenerCtx } from "@milkdown/kit/plugin/listener";
import { getMarkdown } from "@milkdown/kit/utils";
import { resolveLink, type LinkTarget } from "../markdown/links";

type Props = {
  /** Markdown body without frontmatter. */
  markdown: string;
  /** Path of the open file, used to resolve relative links. */
  path: string;
  onLink: (target: LinkTarget) => void;
  /** With onChange the document is editable; onChange gets the editor's markdown on every edit. */
  onChange?: (markdown: string) => void;
  /** Filled with a reader of the current markdown: onChange lags 200 ms behind typing (Milkdown's debounce). */
  readRef?: React.RefObject<(() => string) | null>;
};

/** VisualView renders markdown with Milkdown: editable when onChange is given, read-only otherwise. */
export function VisualView({ markdown, path, onLink, onChange, readRef }: Props) {
  const rootRef = useRef<HTMLDivElement>(null);
  const [ready, setReady] = useState(false);
  const [failed, setFailed] = useState(false);
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;
  const editable = onChange !== undefined;

  useEffect(() => {
    const root = rootRef.current!;
    let editor: Editor | undefined;
    let cancelled = false;
    setReady(false);
    setFailed(false);

    Editor.make()
      .config((ctx) => {
        ctx.set(rootCtx, root);
        ctx.set(defaultValueCtx, markdown);
        ctx.update(editorViewOptionsCtx, (prev) => ({ ...prev, editable: () => editable }));
        ctx.get(listenerCtx).markdownUpdated((_, md) => onChangeRef.current?.(md));
      })
      .use(commonmark)
      .use(gfm)
      .use(listener)
      .create()
      .then((created) => {
        if (cancelled) {
          void created.destroy();
          return;
        }
        editor = created;
        if (readRef) readRef.current = () => created.action(getMarkdown());
        setReady(true);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });

    return () => {
      cancelled = true;
      if (readRef) readRef.current = null;
      void editor?.destroy();
      root.replaceChildren();
    };
  }, [markdown, editable, readRef]);

  // resolveLink decides where a link goes. While editing, a plain click
  // places the cursor and Ctrl/Cmd+click follows the link.
  const onClick = (e: React.MouseEvent) => {
    const a = (e.target as HTMLElement).closest("a");
    if (!a) return;
    e.preventDefault();
    if (editable && !(e.ctrlKey || e.metaKey)) return;
    onLink(resolveLink(a.getAttribute("href") ?? "", path));
  };

  return (
    <>
      {failed && (
        <p className="status error" role="alert">
          Не удалось отобразить документ. Откройте режим Markdown.
        </p>
      )}
      <div ref={rootRef} className="doc" data-ready={ready} onClick={onClick} />
    </>
  );
}
