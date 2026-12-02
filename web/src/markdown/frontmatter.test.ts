import { describe, expect, test } from "vitest";
import { splitFrontmatter } from "./frontmatter";

describe("splitFrontmatter", () => {
  test.each([
    ["no frontmatter", "# Title\n", "", "# Title\n"],
    ["simple", "---\ntitle: A\n---\n# Title\n", "---\ntitle: A\n---\n", "# Title\n"],
    ["keeps comments and order", "---\nb: 1 # note\na: 2\n---\nbody", "---\nb: 1 # note\na: 2\n---\n", "body"],
    ["crlf", "---\r\ntitle: A\r\n---\r\nbody", "---\r\ntitle: A\r\n---\r\n", "body"],
    ["frontmatter only", "---\ntitle: A\n---", "---\ntitle: A\n---", ""],
    ["thematic break later is not frontmatter", "# T\n\n---\n\ntext\n", "", "# T\n\n---\n\ntext\n"],
    ["must start at first byte", "\n---\na: 1\n---\n", "", "\n---\na: 1\n---\n"],
    ["unclosed", "---\ntitle: A\n# Title\n", "", "---\ntitle: A\n# Title\n"],
  ])("%s", (_, input, frontmatter, body) => {
    const got = splitFrontmatter(input);
    expect(got).toEqual({ frontmatter, body });
    expect(got.frontmatter + got.body).toBe(input);
  });
});
