import { describe, expect, test } from "vitest";
import { preserveSource, sameMeaning } from "./preserve";

const original = `# Лимиты

Документ описывает ограничения,
перенесённые по ширине 80 символов.

- Неверифицированный: **5 000 ₽**
- Верифицированный: **15 000 ₽**

| Тип | Лимит |
|---|---:|
| A | 1 |
`;

// What a typical editor returns for the untouched document: "*" bullets,
// joined soft wraps, padded table, no final newline.
const restyled = `# Лимиты

Документ описывает ограничения, перенесённые по ширине 80 символов.

* Неверифицированный: **5 000 ₽**
* Верифицированный: **15 000 ₽**

| Тип | Лимит |
| --- | ----: |
| A   |     1 |`;

describe("preserveSource", () => {
  test("identical input is returned as is", () => {
    expect(preserveSource(original, original)).toBe(original);
  });

  test("restyled but unchanged document keeps the original bytes", () => {
    expect(preserveSource(original, restyled)).toBe(original);
  });

  test("edit in one block changes only that block", () => {
    const edited = restyled.replace("* Верифицированный: **15 000 ₽**", "* Верифицированный: **20 000 ₽**");

    const got = preserveSource(original, edited);

    expect(got).toBe(original.replace(
      "- Неверифицированный: **5 000 ₽**\n- Верифицированный: **15 000 ₽**",
      "* Неверифицированный: **5 000 ₽**\n* Верифицированный: **20 000 ₽**",
    ));
  });

  test("new block is inserted between preserved neighbours", () => {
    const edited = restyled.replace("* Неверифицированный", "## Новый раздел\n\n* Неверифицированный");

    const got = preserveSource(original, edited);

    expect(got).toContain("перенесённые по ширине 80 символов.\n\n## Новый раздел\n\n- Неверифицированный");
    expect(sameMeaning(got, edited)).toBe(true);
  });

  test("deleted block disappears, neighbours keep their text", () => {
    const edited = restyled.replace("Документ описывает ограничения, перенесённые по ширине 80 символов.\n\n", "");

    const got = preserveSource(original, edited);

    expect(got).toBe(original.replace("Документ описывает ограничения,\nперенесённые по ширине 80 символов.\n\n", ""));
  });

  test("final newline follows the original file", () => {
    expect(preserveSource("# A\n", "# B")).toBe("# B\n");
    expect(preserveSource("# A", "# B\n")).toBe("# B");
  });

  test("empty documents", () => {
    expect(preserveSource("", "# New\n")).toBe("# New");
    expect(preserveSource("# Old\n", "")).toBe("\n");
  });

  test.each([
    ["soft wrap vs one line", "a\nb\n", "a b\n", true],
    ["star vs dash bullets", "* a\n", "- a\n", true],
    ["setext vs atx", "T\n=\n", "# T\n", true],
    ["fence style", "```js\nx\n```\n", "~~~js\nx\n~~~\n", true],
    ["changed word", "a b\n", "a c\n", false],
    ["bold vs italic", "**a**\n", "*a*\n", false],
    ["hard break vs soft break", "a  \nb\n", "a\nb\n", false],
    ["code language", "```js\nx\n```\n", "```ts\nx\n```\n", false],
  ])("sameMeaning: %s", (_, x, y, want) => {
    expect(sameMeaning(x, y)).toBe(want);
  });
});
