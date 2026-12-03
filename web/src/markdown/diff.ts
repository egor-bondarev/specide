// Line diff of a markdown source, shown before a commit.

export type DiffLine =
  | { kind: "same"; text: string; oldNo: number; newNo: number }
  | { kind: "del"; text: string; oldNo: number }
  | { kind: "add"; text: string; newNo: number };

/** A hunk is a run of changes with up to `context` unchanged lines around it. */
export type Hunk = DiffLine[];

// shortcut: past this many LCS cells the diff shows the whole middle as replaced; enough for specs, use Myers if files grow.
const MAX_CELLS = 20_000_000;

const lines = (s: string) => (s === "" ? [] : s.replace(/\n$/, "").split("\n"));

/** diffLines returns the hunks that turn `before` into `after`; none when they are equal. */
export function diffLines(before: string, after: string, context = 3): Hunk[] {
  const a = lines(before);
  const b = lines(after);
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let endA = a.length;
  let endB = b.length;
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--;
    endB--;
  }

  const all: DiffLine[] = [];
  for (let i = 0; i < start; i++) all.push({ kind: "same", text: a[i], oldNo: i + 1, newNo: i + 1 });
  middle(a, b, start, endA, endB, all);
  for (let i = endA, j = endB; i < a.length; i++, j++) all.push({ kind: "same", text: a[i], oldNo: i + 1, newNo: j + 1 });
  return hunks(all, context);
}

function middle(a: string[], b: string[], start: number, endA: number, endB: number, out: DiffLine[]) {
  const n = endA - start;
  const m = endB - start;
  if ((n + 1) * (m + 1) > MAX_CELLS) {
    for (let i = start; i < endA; i++) out.push({ kind: "del", text: a[i], oldNo: i + 1 });
    for (let j = start; j < endB; j++) out.push({ kind: "add", text: b[j], newNo: j + 1 });
    return;
  }
  // lcs[i][j]: longest common subsequence of a[start+i..endA) and b[start+j..endB).
  const w = m + 1;
  const lcs = new Int32Array((n + 1) * w);
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      lcs[i * w + j] =
        a[start + i] === b[start + j] ? lcs[(i + 1) * w + j + 1] + 1 : Math.max(lcs[(i + 1) * w + j], lcs[i * w + j + 1]);
    }
  }
  let i = 0;
  let j = 0;
  while (i < n || j < m) {
    if (i < n && j < m && a[start + i] === b[start + j]) {
      out.push({ kind: "same", text: a[start + i], oldNo: start + i + 1, newNo: start + j + 1 });
      i++;
      j++;
    } else if (j >= m || (i < n && lcs[(i + 1) * w + j] >= lcs[i * w + j + 1])) {
      out.push({ kind: "del", text: a[start + i], oldNo: start + i + 1 });
      i++;
    } else {
      out.push({ kind: "add", text: b[start + j], newNo: start + j + 1 });
      j++;
    }
  }
}

function hunks(all: DiffLine[], context: number): Hunk[] {
  const keep = new Array<boolean>(all.length).fill(false);
  all.forEach((line, k) => {
    if (line.kind === "same") return;
    for (let c = Math.max(0, k - context); c <= Math.min(all.length - 1, k + context); c++) keep[c] = true;
  });
  const out: Hunk[] = [];
  let cur: Hunk | null = null;
  all.forEach((line, k) => {
    if (!keep[k]) {
      cur = null;
      return;
    }
    if (!cur) out.push((cur = []));
    cur.push(line);
  });
  return out;
}
