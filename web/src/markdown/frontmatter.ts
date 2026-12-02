// Frontmatter is the optional YAML block at the very start of a markdown file:
//
//   ---
//   title: Limits
//   ---
//
// Spec IDE never parses or rewrites it (ADR 0005): it is cut off before the
// editor sees the document and glued back byte for byte on save.

const pattern = /^---\r?\n[\s\S]*?\r?\n---[ \t]*(?:\r?\n|$)/;

export type SplitMarkdown = {
  /** The frontmatter block including both fences and the trailing newline, or "". */
  frontmatter: string;
  /** Everything after the frontmatter. */
  body: string;
};

export function splitFrontmatter(markdown: string): SplitMarkdown {
  const match = pattern.exec(markdown);
  if (!match) return { frontmatter: "", body: markdown };
  return { frontmatter: match[0], body: markdown.slice(match[0].length) };
}
