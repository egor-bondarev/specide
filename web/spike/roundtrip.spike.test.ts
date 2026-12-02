// Spike: how well do WYSIWYG candidates preserve markdown when a file is
// opened and saved without edits?
//
// Corpus: spike/corpus plus any directories listed in SPIKE_CORPUS
// (separated by ":"). Run: pnpm spike
// Output: spike/report.md (summary) and spike/out/<candidate>/ (serialized files).
//
// Frontmatter is cut off before the editor and glued back verbatim, as
// ADR 0005 prescribes, so it never counts against a candidate.

import { mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from "node:fs";
import { basename, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, describe, expect, test } from "vitest";
import { diffLines } from "diff";

import { candidates } from "./candidates";
import { splitFrontmatter } from "../src/markdown/frontmatter";
import { preserveSource, sameMeaning } from "../src/markdown/preserve";

const here = dirname(fileURLToPath(import.meta.url));

type Outcome = "exact" | "trailing-newline" | "changed" | "error";
type Result = {
  file: string;
  outcome: Outcome;
  idempotent: boolean;
  changedLines: number;
  /** Byte-identical after the source-preserving layer. */
  preservedExact: boolean;
  /** Lines changed beyond the simulated one-paragraph edit, after preservation. */
  editNoise: number | null;
  error?: string;
};

// Simulates an analyst appending text to the first paragraph: the editor
// output for the edited document is what the editor would produce after
// that edit. Returns null when the document has no plain paragraph.
function editFirstParagraph(body: string): string | null {
  const m = /(^|\n\n)([^\n#>|`\-*\d<~ ][^\n]*)/.exec(body);
  if (!m) return null;
  const at = m.index + m[0].length;
  return body.slice(0, at) + " (правка)" + body.slice(at);
}

function collect(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return name === "node_modules" || name.startsWith(".") ? [] : collect(p);
    return name.toLowerCase().endsWith(".md") ? [p] : [];
  });
}

const corpusDirs = [join(here, "corpus"), ...(process.env.SPIKE_CORPUS ?? "").split(":").filter(Boolean).map((d) => resolve(d))];
const files = corpusDirs.flatMap(collect).sort();
const label = (f: string) => {
  const dir = corpusDirs.find((d) => f.startsWith(d + "/"))!;
  return `${basename(dir)}/${relative(dir, f)}`;
};

function changedLineCount(a: string, b: string): number {
  return diffLines(a, b)
    .filter((part) => part.added || part.removed)
    .reduce((n, part) => n + (part.count ?? 0), 0);
}

const results = new Map<string, Result[]>();
const outDir = join(here, "out");
rmSync(outDir, { recursive: true, force: true });

describe.each(candidates)("$name", (candidate) => {
  const rows: Result[] = [];
  results.set(candidate.name, rows);

  test.each(files)("%s", async (file) => {
    const original = readFileSync(file, "utf8");
    const { frontmatter, body } = splitFrontmatter(original);
    let result: Result;
    try {
      const once = frontmatter + (await candidate.roundTrip(body));
      const twice = frontmatter + (await candidate.roundTrip(splitFrontmatter(once).body));
      const outcome: Outcome =
        once === original ? "exact" : once.trimEnd() === original.trimEnd() ? "trailing-newline" : "changed";
      const preserved = frontmatter + preserveSource(body, splitFrontmatter(once).body);
      expect(sameMeaning(preserved, once), "preserved text must mean the same as editor output").toBe(true);

      let editNoise: number | null = null;
      const editedSource = editFirstParagraph(body);
      if (editedSource !== null) {
        const editorOut = await candidate.roundTrip(editedSource);
        editNoise = changedLineCount(editedSource, preserveSource(body, editorOut));
      }

      result = {
        file: label(file),
        outcome,
        idempotent: once === twice,
        changedLines: changedLineCount(original, once),
        preservedExact: preserved === original,
        editNoise,
      };

      const target = join(outDir, candidate.name, label(file));
      mkdirSync(dirname(target), { recursive: true });
      writeFileSync(target, once);
    } catch (e) {
      if (String(e).includes("must mean the same")) throw e;
      result = { file: label(file), outcome: "error", idempotent: false, changedLines: 0, preservedExact: false, editNoise: null, error: String(e).split("\n")[0] };
    }
    rows.push(result);
    expect(result).toBeDefined();
  });
});

afterAll(() => {
  const lines: string[] = [];
  const pct = (n: number) => `${Math.round((100 * n) / files.length)}%`;
  lines.push("# Spike: round-trip markdown", "");
  lines.push(`Файлов в корпусе: ${files.length}. Каталоги: ${corpusDirs.map((d) => relative(join(here, ".."), d)).join(", ")}.`, "");
  lines.push("«Без изменений» — файл после открытия и сохранения совпал байт в байт. «Только финальный перевод строки» — отличается лишь переводом строки в конце файла. «Стабилен» — повторное сохранение уже ничего не меняет.", "");
  lines.push("«С сохранением исходника» — после слоя preserveSource, который оставляет исходный текст блоков, не изменившихся по смыслу. «Шум при правке» — сколько строк изменилось сверх самой правки, когда в первый абзац дописан текст (идеал 0).", "");
  lines.push("| Редактор | Без изменений | + только финальный перевод строки | Ошибки | Стабилен | Изменённых строк всего | С сохранением исходника | Шум при правке, строк |");
  lines.push("|---|---:|---:|---:|---:|---:|---:|---:|");
  for (const [name, rows] of results) {
    const count = (o: Outcome) => rows.filter((r) => r.outcome === o).length;
    const exact = count("exact");
    const nearly = exact + count("trailing-newline");
    lines.push(
      `| ${name} | ${exact} (${pct(exact)}) | ${nearly} (${pct(nearly)}) | ${count("error")} | ${rows.filter((r) => r.idempotent).length} | ${rows.reduce((n, r) => n + r.changedLines, 0)} | ${rows.filter((r) => r.preservedExact).length} (${pct(rows.filter((r) => r.preservedExact).length)}) | ${rows.reduce((n, r) => n + (r.editNoise ?? 0), 0)} |`,
    );
  }
  lines.push("", "## По файлам", "");
  lines.push(`| Файл | ${[...results.keys()].join(" | ")} |`);
  lines.push(`|---|${[...results.keys()].map(() => "---").join("|")}|`);
  for (const file of files.map(label)) {
    const cells = [...results.values()].map((rows) => {
      const r = rows.find((x) => x.file === file);
      if (!r) return "—";
      if (r.outcome === "error") return `ошибка: ${r.error?.slice(0, 60)}`;
      const raw = r.outcome === "exact" ? "✓" : r.outcome === "trailing-newline" ? "✓ (перевод строки)" : `${r.changedLines} стр.${r.idempotent ? "" : ", нестабилен"}`;
      const kept = r.preservedExact ? "✓" : "✗";
      const noise = r.editNoise === null ? "—" : String(r.editNoise);
      return `${raw} → ${kept}, шум ${noise}`;
    });
    lines.push(`| ${file} | ${cells.join(" | ")} |`);
  }
  writeFileSync(join(here, "report.md"), lines.join("\n") + "\n");
});
