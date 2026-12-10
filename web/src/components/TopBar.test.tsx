// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { ApiRequestError, type BranchList, type User } from "../api/client";
import { TopBar } from "./TopBar";

afterEach(cleanup);

const branches: BranchList = {
  defaultBranch: "main",
  branches: [
    { name: "feature/limits", commit: "a" },
    { name: "main", commit: "b" },
  ],
};
const anna: User = { login: "anna", name: "Анна", email: "anna@example.com", role: "editor" };

function show(onLogout = vi.fn().mockResolvedValue(undefined), onBranch = vi.fn()) {
  render(
    <TopBar branches={branches} branch="main" onBranch={onBranch} readOnlyReason={null} user={anna} onLogout={onLogout} />,
  );
  return { trigger: screen.getByRole("button", { name: /main/ }), onBranch };
}

describe("TopBar", () => {
  test("choosing a branch keeps focus on the branch button", async () => {
    const { trigger, onBranch } = show();
    fireEvent.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");

    const option = screen.getByRole("button", { name: "feature/limits" });
    option.focus();
    fireEvent.click(option);

    expect(onBranch).toHaveBeenCalledWith("feature/limits");
    await waitFor(() => expect(trigger.getAttribute("aria-expanded")).toBe("false"));
    expect(document.activeElement).toBe(trigger);
  });

  test("a refused switch keeps the menu open and names the conflicting files", async () => {
    const conflict = new ApiRequestError(409, { code: "SWITCH_CONFLICT", message: "", files: ["README.md", "specs/a.md"] });
    const { trigger } = show(undefined, vi.fn().mockRejectedValue(conflict));
    fireEvent.click(trigger);

    fireEvent.click(screen.getByRole("button", { name: "feature/limits" }));

    expect((await screen.findByRole("alert")).textContent).toContain("Файлы: README.md, specs/a.md.");
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
  });

  test("an editor creates a branch from the menu", async () => {
    const onCreate = vi.fn().mockResolvedValue(undefined);
    render(
      <TopBar branches={branches} branch="main" onBranch={vi.fn()} onCreateBranch={onCreate} readOnlyReason={null} user={anna} onLogout={vi.fn()} />,
    );
    const trigger = screen.getByRole("button", { name: /main/ });
    fireEvent.click(trigger);
    const create = screen.getByRole("button", { name: "Создать" });
    expect((create as HTMLButtonElement).disabled).toBe(true);

    fireEvent.change(screen.getByLabelText("Новая ветка от main"), { target: { value: "  limits  " } });
    fireEvent.click(create);

    expect(onCreate).toHaveBeenCalledWith("limits");
    await waitFor(() => expect(trigger.getAttribute("aria-expanded")).toBe("false"));
  });

  test("without onCreateBranch there is no form for a new branch", () => {
    const { trigger } = show();
    fireEvent.click(trigger);

    expect(screen.queryByLabelText(/Новая ветка/)).toBeNull();
  });

  test("Escape closes the menu and returns focus to the branch button", () => {
    const { trigger } = show();
    fireEvent.click(trigger);
    screen.getByRole("button", { name: "feature/limits" }).focus();

    fireEvent.keyDown(document, { key: "Escape" });

    expect(screen.queryByRole("button", { name: "feature/limits" })).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  test("current branch is marked for screen readers", () => {
    const { trigger } = show();
    fireEvent.click(trigger);

    expect(screen.getByRole("button", { name: /основная/ }).getAttribute("aria-current")).toBe("true");
    expect(screen.getByRole("button", { name: "feature/limits" }).getAttribute("aria-current")).toBeNull();
  });

  test("a failed logout says so and lets the user retry", async () => {
    show(vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));

    fireEvent.click(screen.getByRole("button", { name: "Выйти" }));

    expect((await screen.findByRole("alert")).textContent).toBe("Не удалось выйти. Сервер недоступен. Проверьте соединение.");
    expect(screen.getByRole("button", { name: "Выйти" })).toHaveProperty("disabled", false);
  });
});
