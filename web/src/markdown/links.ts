// Decides what a click on a link inside a spec does.
//
// Specs link to each other with relative paths ("../payments/limits.md").
// In the browser such a link would point at the server root, so the viewer
// resolves it against the current file and opens it inside Spec IDE instead.
// Only http, https and mailto leave the app; javascript:, data: and other
// schemes are blocked, because markdown comes from the repository and is not
// trusted.

export type LinkTarget =
  | { kind: "spec"; path: string; hash: string }
  | { kind: "external"; href: string }
  | { kind: "anchor"; hash: string }
  | { kind: "blocked"; reason: string };

const scheme = /^([a-z][a-z0-9+.-]*):/i;
const allowedSchemes = new Set(["http", "https", "mailto"]);

export function resolveLink(rawHref: string, currentPath: string): LinkTarget {
  const href = rawHref.trim();
  if (href === "") return { kind: "blocked", reason: "empty link" };
  if (href.startsWith("#")) return { kind: "anchor", hash: href.slice(1) };

  const m = scheme.exec(href);
  if (m) {
    return allowedSchemes.has(m[1].toLowerCase())
      ? { kind: "external", href }
      : { kind: "blocked", reason: `scheme ${m[1]} is not allowed` };
  }
  if (href.startsWith("//")) return { kind: "external", href: `https:${href}` };

  const [withoutHash, hash = ""] = splitOnce(href, "#");
  const [rawPath] = splitOnce(withoutHash, "?");
  let decoded: string;
  try {
    decoded = decodeURIComponent(rawPath);
  } catch {
    return { kind: "blocked", reason: "malformed link" };
  }

  const base = decoded.startsWith("/") ? [] : currentPath.split("/").slice(0, -1);
  const segments = [...base];
  for (const seg of decoded.split("/")) {
    if (seg === "" || seg === ".") continue;
    if (seg === "..") {
      if (segments.length === 0) return { kind: "blocked", reason: "link leaves the repository" };
      segments.pop();
      continue;
    }
    segments.push(seg);
  }
  const path = segments.join("/");
  if (!path.toLowerCase().endsWith(".md")) return { kind: "blocked", reason: "only markdown files open in Spec IDE" };
  return { kind: "spec", path, hash };
}

function splitOnce(s: string, sep: string): [string, string?] {
  const i = s.indexOf(sep);
  return i < 0 ? [s] : [s.slice(0, i), s.slice(i + 1)];
}
