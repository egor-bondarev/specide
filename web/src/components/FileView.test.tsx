// @vitest-environment jsdom
import { useState } from "react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { ApiRequestError, type FileContent } from "../api/client";
import { FileView, type Edit, type Mode } from "./FileView";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const file: FileContent = { branch: "main", commit: "c0ffee1234", path: "specs/limits.md", blob: "b1", content: "# Лимиты\n" };

function show(edit: Partial<Edit> | null, onDirty = vi.fn(), committed: FileContent = file) {
  const full: Edit | null = edit && {
    modified: false,
    save: vi.fn(async (content: string) => ({ ...file, blob: "b2", content })),
    restore: vi.fn(async () => file),
    ...edit,
  };
  function Harness({ f }: { f: FileContent }) {
    const [mode, setMode] = useState<Mode>("visual");
    return (
      <FileView
        path={f.path}
        file={f}
        loading={false}
        error={null}
        onLink={vi.fn()}
        edit={full}
        onDirty={onDirty}
        mode={mode}
        onMode={setMode}
        base={{ file: committed, error: null }}
      />
    );
  }
  const at = (f: FileContent) => <Harness f={f} />;
  const view = render(at(file));
  const open = (f: FileContent) => view.rerender(at(f));
  fireEvent.click(screen.getByRole("button", { name: "Markdown" }));
  return { edit: full!, onDirty, open };
}

const source = () => screen.getByRole("textbox", { name: "Исходник limits.md" });
const saveButton = () => screen.getByRole("button", { name: "Сохранить" });

describe("FileView editing", () => {
  test("read-only file has no editor and no save buttons", () => {
    show(null);

    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Сохранить" })).toBeNull();
  });

  test("save is available only after an edit and sends the edit with the blob it started from", async () => {
    const { edit, onDirty } = show({});
    expect(saveButton()).toHaveProperty("disabled", true);

    fireEvent.change(source(), { target: { value: "# Лимиты\n\nНовый абзац.\n" } });
    expect(screen.getByText("Есть несохранённые правки")).toBeTruthy();
    expect(onDirty).toHaveBeenLastCalledWith(true);
    fireEvent.click(saveButton());

    await waitFor(() => expect(edit.save).toHaveBeenCalledWith("# Лимиты\n\nНовый абзац.\n", "b1"));
  });

  test("Ctrl+S saves, also with a Russian keyboard layout", async () => {
    const { edit } = show({});
    fireEvent.change(source(), { target: { value: "правка\n" } });

    fireEvent.keyDown(window, { key: "ы", code: "KeyS", ctrlKey: true });

    await waitFor(() => expect(edit.save).toHaveBeenCalledWith("правка\n", "b1"));
  });

  test("a save refused because another tab saved first explains what to do", async () => {
    show({ save: vi.fn().mockRejectedValue(new ApiRequestError(409, { code: "FILE_CHANGED", message: "x" })) });
    fireEvent.change(source(), { target: { value: "правка\n" } });

    fireEvent.click(saveButton());

    expect((await screen.findByRole("alert")).textContent).toMatch(/сохранён в другой вкладке/);
    expect((source() as HTMLTextAreaElement).value).toBe("правка\n");
  });

  test("restore asks first and does nothing when cancelled", () => {
    const { edit } = show({ modified: true });
    vi.spyOn(window, "confirm").mockReturnValue(false);

    fireEvent.click(screen.getByRole("button", { name: "Откатить" }));

    expect(edit.restore).not.toHaveBeenCalled();
  });

  test("restore drops the draft and shows the last commit", async () => {
    const { edit } = show({ modified: true });
    vi.spyOn(window, "confirm").mockReturnValue(true);
    fireEvent.change(source(), { target: { value: "черновик\n" } });

    fireEvent.click(screen.getByRole("button", { name: "Откатить" }));

    await waitFor(() => expect(edit.restore).toHaveBeenCalled());
    await waitFor(() => expect((source() as HTMLTextAreaElement).value).toBe("# Лимиты\n"));
  });

  test("leaving a file drops its draft, so coming back shows the saved text", () => {
    const { open } = show({});
    fireEvent.change(source(), { target: { value: "черновик\n" } });

    open({ ...file, path: "specs/refunds.md", content: "# Возвраты\n" });
    open(file);

    expect((screen.getByRole("textbox") as HTMLTextAreaElement).value).toBe("# Лимиты\n");
  });

  test("restore is disabled when there is nothing to restore", () => {
    show({ modified: false });

    expect(screen.getByRole("button", { name: "Откатить" })).toHaveProperty("disabled", true);
  });
});

describe("FileView changes mode", () => {
  test("a read-only file has no changes mode", () => {
    show(null);

    expect(screen.queryByRole("button", { name: "Сравнение" })).toBeNull();
  });

  test("shows what changed since the last commit, in words for screen readers too", () => {
    show({ modified: true }, vi.fn(), { ...file, content: "# Лимиты старые\n" });

    fireEvent.click(screen.getByRole("button", { name: "Сравнение" }));

    const diff = screen.getByLabelText("Изменения в limits.md");
    expect(diff.querySelector(".dl.del")?.textContent).toBe("1−удалено: # Лимиты старые");
    expect(diff.querySelector(".dl.add")?.textContent).toBe("1+добавлено: # Лимиты");
  });

  test("says so when the file has not changed", () => {
    show({});

    fireEvent.click(screen.getByRole("button", { name: "Сравнение" }));

    expect(screen.getByText("С последнего коммита файл не менялся.")).toBeTruthy();
  });
});
