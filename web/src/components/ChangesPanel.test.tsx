// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { ApiRequestError, type Status } from "../api/client";
import { ChangesPanel } from "./ChangesPanel";

afterEach(cleanup);

const status: Status = {
  branch: "main",
  files: [
    { path: "specs/limits.md", state: "modified", blob: "b1" },
    { path: "specs/refunds.md", state: "modified", blob: "b2" },
  ],
};

function show(onCommit = vi.fn().mockResolvedValue("abcdef1234567"), onOpen = vi.fn(), st = status) {
  render(<ChangesPanel status={st} error={null} activePath={null} dirty={false} onOpen={onOpen} onCommit={onCommit} />);
  return { onCommit, onOpen };
}

const commitButton = () => screen.getByRole("button", { name: /Сделать коммит/ });
const typeMessage = (text: string) => fireEvent.change(screen.getByLabelText("Сообщение коммита"), { target: { value: text } });

describe("ChangesPanel", () => {
  test("commits the checked files with the blobs from the status and reports the commit", async () => {
    const { onCommit } = show();
    fireEvent.click(screen.getByRole("checkbox", { name: "Включить specs/refunds.md в коммит" }));
    typeMessage("Add daily limit");

    expect(commitButton().textContent).toBe("Сделать коммит (1)");
    fireEvent.click(commitButton());

    expect(await screen.findByRole("status")).toHaveProperty("textContent", "Коммит abcdef1 создан в ветке main.");
    expect(onCommit).toHaveBeenCalledWith("Add daily limit", [{ path: "specs/limits.md", blob: "b1" }]);
    expect(screen.getByLabelText("Сообщение коммита")).toHaveProperty("value", "");
  });

  test("commit needs a message and at least one file", () => {
    show();
    expect(commitButton()).toHaveProperty("disabled", true);

    typeMessage("msg");
    expect(commitButton()).toHaveProperty("disabled", false);

    for (const box of screen.getAllByRole("checkbox")) fireEvent.click(box);
    expect(commitButton()).toHaveProperty("disabled", true);
  });

  test("a refused commit keeps the message and explains why", async () => {
    show(vi.fn().mockRejectedValue(new ApiRequestError(409, { code: "FILE_CHANGED", message: "x" })));
    typeMessage("msg");

    fireEvent.click(commitButton());

    expect((await screen.findByRole("alert")).textContent).toMatch(/Файлы изменились/);
    expect(screen.getByLabelText("Сообщение коммита")).toHaveProperty("value", "msg");
  });

  test("a file name opens the file", () => {
    const { onOpen } = show();

    fireEvent.click(screen.getByRole("button", { name: /specs\/limits\.md/ }));

    expect(onOpen).toHaveBeenCalledWith("specs/limits.md");
  });

  test("without changes there is nothing to commit", () => {
    show(undefined, undefined, { branch: "main", files: [] });

    expect(screen.getByText("Изменений нет. Сохранённые правки появятся здесь.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Сделать коммит/ })).toBeNull();
  });
});
