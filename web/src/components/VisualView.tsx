import { useEffect, useRef, useState } from "react";
import { Editor, defaultValueCtx, editorViewOptionsCtx, rootCtx } from "@milkdown/kit/core";
import { commonmark } from "@milkdown/kit/preset/commonmark";
import { gfm } from "@milkdown/kit/preset/gfm";
import { resolveLink, type LinkTarget } from "../markdown/links";

type Props = {
  /** Markdown body without frontmatter. */
  markdown: string;
  /** Path of the open file, used to resolve relative links. */
  path: string;
  onLink: (target: LinkTarget) => void;
};

/**
 * VisualView renders markdown with Milkdown, read-only. Editing arrives with
 * the per-user clones in 0.4; the same editor instance will become editable.
 */
export function VisualView({ markdown, path, onLink }: Props) {
  const rootRef = useRef<HTMLDivElement>(null);
  const [ready, setReady] = useState(false);
  const [failed, setFailed] = useState(false);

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
        ctx.update(editorViewOptionsCtx, (prev) => ({ ...prev, editable: () => false }));
      })
      .use(commonmark)
      .use(gfm)
      .create()
      .then((created) => {
        if (cancelled) {
          void created.destroy();
          return;
        }
        editor = created;
        setReady(true);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });

    return () => {
      cancelled = true;
      void editor?.destroy();
      root.replaceChildren();
    };
  }, [markdown]);

  // Links in a read-only document never navigate the page by themselves:
  // resolveLink decides whether to open a spec, an external page or nothing.
  const onClick = (e: React.MouseEvent) => {
    const a = (e.target as HTMLElement).closest("a");
    if (!a) return;
    e.preventDefault();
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
