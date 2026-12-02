// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import { VisualView } from "./VisualView";

afterEach(cleanup);

async function show(markdown: string, onLink = vi.fn()) {
  const view = render(<VisualView markdown={markdown} path="specs/payments/refunds.md" onLink={onLink} />);
  const doc = view.container.querySelector<HTMLElement>(".doc")!;
  await waitFor(() => expect(doc.dataset.ready).toBe("true"));
  return { view, doc, onLink };
}

describe("VisualView", () => {
  test("renders markdown as a document", async () => {
    const { doc } = await show(
      "# Лимиты платежей\n\n- Суточный: **50 000 ₽**\n\nКод `LIMIT_EXCEEDED`.\n\n| Код | Описание |\n|---|---|\n| A | Б |\n",
    );

    expect(doc.querySelector("h1")?.textContent).toBe("Лимиты платежей");
    expect(doc.querySelector("li strong")?.textContent).toBe("50 000 ₽");
    expect(doc.querySelector("code")?.textContent).toBe("LIMIT_EXCEEDED");
    expect(doc.querySelectorAll("table td, table th")).toHaveLength(4);
  });

  test("is read-only", async () => {
    const { doc } = await show("Текст\n");

    expect(doc.querySelector(".ProseMirror")?.getAttribute("contenteditable")).toBe("false");
  });

  test("raw HTML from the repository is shown, never executed", async () => {
    const win = window as unknown as { pwned?: boolean };
    const { doc } = await show(
      'До\n\n<img src="x" onerror="window.pwned = true">\n\n<script>window.pwned = true</script>\n\nПосле\n',
    );

    // ProseMirror adds its own <img class="ProseMirror-separator">; look for the injected one.
    expect(doc.querySelector('img[src="x"], [onerror]')).toBeNull();
    expect(doc.querySelector("script")).toBeNull();
    expect(win.pwned).toBeUndefined();
    expect(doc.textContent).toContain("После");
  });

  test("relative link opens another spec inside the app", async () => {
    const { doc, onLink } = await show("См. [лимиты](../payments/limits.md#лимиты).\n");

    const link = doc.querySelector("a")!;
    const event = new MouseEvent("click", { bubbles: true, cancelable: true });
    link.dispatchEvent(event);

    expect(event.defaultPrevented).toBe(true);
    expect(onLink).toHaveBeenCalledWith({ kind: "spec", path: "specs/payments/limits.md", hash: "лимиты" });
  });

  test("dangerous link is blocked and does not navigate", async () => {
    const { doc, onLink } = await show("[нажми](javascript:alert(1))\n");

    const link = doc.querySelector("a");
    if (link) {
      fireEvent.click(link);
      expect(onLink).toHaveBeenCalledWith(expect.objectContaining({ kind: "blocked" }));
    } else {
      // Milkdown may drop the unsafe href entirely; then there is nothing to click.
      expect(doc.textContent).toContain("нажми");
    }
  });

  test("new content replaces the old document", async () => {
    const { view, doc } = await show("# Первый\n");

    view.rerender(<VisualView markdown={"# Второй\n"} path="a.md" onLink={vi.fn()} />);

    await waitFor(() => expect(doc.querySelector("h1")?.textContent).toBe("Второй"));
    expect(doc.querySelectorAll("h1")).toHaveLength(1);
  });
});
