import { describe, expect, test } from "vitest";
import { ancestors, buildTree } from "./tree";

describe("buildTree", () => {
  test("nests files into folders, folders first", () => {
    const tree = buildTree(["README.md", "specs/payments/limits.md", "specs/onboarding/roles.md", "specs/overview.md"]);

    expect(tree).toEqual([
      {
        kind: "folder",
        name: "specs",
        path: "specs",
        children: [
          {
            kind: "folder",
            name: "onboarding",
            path: "specs/onboarding",
            children: [{ kind: "file", name: "roles.md", path: "specs/onboarding/roles.md" }],
          },
          {
            kind: "folder",
            name: "payments",
            path: "specs/payments",
            children: [{ kind: "file", name: "limits.md", path: "specs/payments/limits.md" }],
          },
          { kind: "file", name: "overview.md", path: "specs/overview.md" },
        ],
      },
      { kind: "file", name: "README.md", path: "README.md" },
    ]);
  });

  test("sorts names naturally and case-insensitively, Cyrillic before Latin as in Russian locale", () => {
    const names = buildTree(["SR-10.md", "sr-2.md", "Лимиты.md", "архитектура.md"]).map((n) => n.name);

    expect(names).toEqual(["архитектура.md", "Лимиты.md", "sr-2.md", "SR-10.md"]);
  });

  test("empty list gives empty tree", () => {
    expect(buildTree([])).toEqual([]);
  });
});

describe("ancestors", () => {
  test.each([
    ["README.md", []],
    ["specs/a.md", ["specs"]],
    ["specs/payments/limits.md", ["specs", "specs/payments"]],
  ])("%s", (path, want) => {
    expect(ancestors(path)).toEqual(want);
  });
});
