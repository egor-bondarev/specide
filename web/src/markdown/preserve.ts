// Source-preserving save.
//
// WYSIWYG editors re-serialize the whole document in their own style: "-"
// bullets become "*", tables get padded, soft line wraps disappear. Saved as
// is, a one-word edit would show up in git as a diff over the whole file.
//
// preserveSource takes the original file and the editor output and keeps the
// original text of every top-level block whose meaning did not change. Only
// blocks the analyst actually edited are written in the editor's style.
// Meaning is compared on the markdown syntax tree (mdast) without positions,
// so stylistic differences such as "*" vs "-" or "```" vs "~~~" do not count
// as changes.
//
// Invariant: the result always means exactly what the editor output means.

import { fromMarkdown } from "mdast-util-from-markdown";
import { gfmFromMarkdown } from "mdast-util-gfm";
import { gfm } from "micromark-extension-gfm";
import type { Nodes } from "mdast";

type Block = { start: number; end: number; key: string };

function parse(markdown: string) {
  return fromMarkdown(markdown, { extensions: [gfm()], mdastExtensions: [gfmFromMarkdown()] });
}

/** semanticKey identifies what a node means, ignoring how it is written. */
export function semanticKey(node: Nodes): string {
  return JSON.stringify(meaning(node));
}

function meaning(node: Nodes): unknown {
  const { position: _position, ...rest } = node as Nodes & { children?: Nodes[] };
  if (rest.type === "text") {
    // A soft line break inside a paragraph renders as a space, so a re-wrapped
    // paragraph is still the same paragraph.
    return { ...rest, value: rest.value.replace(/[ \t]*\n[ \t]*/g, " ") };
  }
  if ("children" in rest && Array.isArray(rest.children)) {
    return { ...rest, children: rest.children.map(meaning) };
  }
  return rest;
}

function blocks(markdown: string): Block[] {
  return parse(markdown).children.map((node) => ({
    start: node.position!.start.offset!,
    end: node.position!.end.offset!,
    key: semanticKey(node),
  }));
}

type Op = { kind: "keep"; a: number; b: number } | { kind: "insert"; b: number };

// Longest common subsequence of block keys: blocks present in both documents
// keep their original text, everything else comes from the editor output.
function align(a: Block[], b: Block[]): Op[] {
  const lcs = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      lcs[i][j] = a[i].key === b[j].key ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }
  const ops: Op[] = [];
  let i = 0;
  let j = 0;
  while (j < b.length) {
    if (i < a.length && a[i].key === b[j].key) {
      ops.push({ kind: "keep", a: i++, b: j++ });
    } else if (i < a.length && lcs[i + 1][j] >= lcs[i][j + 1]) {
      i++; // block deleted in the editor
    } else {
      ops.push({ kind: "insert", b: j++ });
    }
  }
  return ops;
}

const trailingNewlines = (s: string) => /\n*$/.exec(s)![0];

export function preserveSource(original: string, edited: string): string {
  if (original === edited) return original;
  const a = blocks(original);
  const b = blocks(edited);
  const ops = align(a, b);

  let out = "";
  let prev: Op | undefined;
  for (const op of ops) {
    if (op.kind === "keep") {
      if (!prev) out += original.slice(0, a[op.a].start);
      else if (prev.kind === "keep" && prev.a === op.a - 1) out += original.slice(a[prev.a].end, a[op.a].start);
      else if (prev.kind === "insert" && prev.b === op.b - 1) out += edited.slice(b[prev.b].end, b[op.b].start);
      else out += "\n\n";
      out += original.slice(a[op.a].start, a[op.a].end);
    } else {
      if (!prev) out += edited.slice(0, b[op.b].start);
      else if (prev.b === op.b - 1) out += edited.slice(b[prev.b].end, b[op.b].start);
      else out += "\n\n";
      out += edited.slice(b[op.b].start, b[op.b].end);
    }
    prev = op;
  }
  // The file ends the way it ended before: editors tend to drop the final newline.
  return out.replace(/\n*$/, "") + trailingNewlines(original);
}

/** sameMeaning reports whether two markdown documents have the same syntax tree. */
export function sameMeaning(x: string, y: string): boolean {
  const kx = parse(x).children.map(semanticKey);
  const ky = parse(y).children.map(semanticKey);
  return kx.length === ky.length && kx.every((k, i) => k === ky[i]);
}
