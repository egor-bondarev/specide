// Round-trip adapters for the WYSIWYG candidates. Each one loads markdown into
// a real editor instance (in jsdom) and serializes it back without edits.
// That is exactly what happens when an analyst opens a file and saves it.

import { createRef } from "react";
import { act, render } from "@testing-library/react";

import { Editor as TiptapEditor } from "@tiptap/core";
import StarterKit from "@tiptap/starter-kit";
import { Markdown } from "@tiptap/markdown";
import { TableKit } from "@tiptap/extension-table";

import { Editor as MilkdownEditor, defaultValueCtx, rootCtx } from "@milkdown/kit/core";
import { commonmark } from "@milkdown/kit/preset/commonmark";
import { gfm } from "@milkdown/kit/preset/gfm";
import { getMarkdown } from "@milkdown/kit/utils";

import {
  MDXEditor,
  type MDXEditorMethods,
  codeBlockPlugin,
  codeMirrorPlugin,
  headingsPlugin,
  linkPlugin,
  listsPlugin,
  quotePlugin,
  tablePlugin,
  thematicBreakPlugin,
} from "@mdxeditor/editor";

export type Candidate = {
  name: string;
  roundTrip: (markdown: string) => Promise<string>;
};

const tiptap: Candidate = {
  name: "TipTap",
  async roundTrip(markdown) {
    const editor = new TiptapEditor({
      extensions: [StarterKit, TableKit, Markdown],
      content: markdown,
      contentType: "markdown",
    });
    try {
      return editor.getMarkdown();
    } finally {
      editor.destroy();
    }
  },
};

const milkdown: Candidate = {
  name: "Milkdown",
  async roundTrip(markdown) {
    const root = document.createElement("div");
    document.body.appendChild(root);
    const editor = await MilkdownEditor.make()
      .config((ctx) => {
        ctx.set(rootCtx, root);
        ctx.set(defaultValueCtx, markdown);
      })
      .use(commonmark)
      .use(gfm)
      .create();
    try {
      return editor.action(getMarkdown());
    } finally {
      await editor.destroy();
      root.remove();
    }
  },
};

const codeLanguages = { "": "Text", json: "JSON", http: "HTTP", sql: "SQL", ts: "TypeScript", bash: "Bash", yaml: "YAML" };

const mdxeditor: Candidate = {
  name: "MDXEditor",
  async roundTrip(markdown) {
    const ref = createRef<MDXEditorMethods>();
    let parseError: string | undefined;
    let view!: ReturnType<typeof render>;
    await act(async () => {
      view = render(
        <MDXEditor
          ref={ref}
          markdown={markdown}
          onError={(e) => {
            parseError = e.error;
          }}
          plugins={[
            headingsPlugin(),
            listsPlugin(),
            quotePlugin(),
            linkPlugin(),
            thematicBreakPlugin(),
            tablePlugin(),
            codeBlockPlugin({ defaultCodeBlockLanguage: "" }),
            codeMirrorPlugin({ codeBlockLanguages: codeLanguages }),
          ]}
        />,
      );
    });
    try {
      if (parseError) {
        throw new Error(`MDXEditor rejected the markdown: ${parseError}`);
      }
      return ref.current!.getMarkdown();
    } finally {
      view.unmount();
    }
  },
};

export const candidates = [tiptap, milkdown, mdxeditor];
