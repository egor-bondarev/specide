import { describe, expect, test } from "vitest";
import { diffLines, type Hunk } from "./diff";

// render shows a hunk the way a unified diff does: " " same, "-" deleted, "+" added.
const render = (h: Hunk) => h.map((l) => ({ same: " ", del: "-", add: "+" })[l.kind] + l.text);

describe("diffLines", () => {
  test("equal texts have no hunks", () => {
    expect(diffLines("a\nb\n", "a\nb\n")).toEqual([]);
  });

  test("a changed line is a deletion plus an addition with line numbers on both sides", () => {
    const [h] = diffLines("# A\n\nold\n", "# A\n\nnew\n");

    expect(render(h)).toEqual([" # A", " ", "-old", "+new"]);
    expect(h[2]).toEqual({ kind: "del", text: "old", oldNo: 3 });
    expect(h[3]).toEqual({ kind: "add", text: "new", newNo: 3 });
  });

  test("unchanged lines far from a change are left out, separate changes make separate hunks", () => {
    const before = Array.from({ length: 20 }, (_, i) => `line ${i + 1}`).join("\n") + "\n";
    const after = before.replace("line 2\n", "line two\n").replace("line 18\n", "line eighteen\n");

    const result = diffLines(before, after, 1);

    expect(result.map(render)).toEqual([
      [" line 1", "-line 2", "+line two", " line 3"],
      [" line 17", "-line 18", "+line eighteen", " line 19"],
    ]);
  });

  test("insertion in the middle keeps the lines around it as unchanged", () => {
    const [h] = diffLines("a\nb\nc\n", "a\nb\nx\nc\n");

    expect(render(h)).toEqual([" a", " b", "+x", " c"]);
    expect(h[3]).toEqual({ kind: "same", text: "c", oldNo: 3, newNo: 4 });
  });

  test("a new file is all additions, an emptied file all deletions", () => {
    expect(render(diffLines("", "a\nb\n")[0])).toEqual(["+a", "+b"]);
    expect(render(diffLines("a\n", "")[0])).toEqual(["-a"]);
  });
});
