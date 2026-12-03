// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { BranchList, User } from "../api/client";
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
  test("choosing a branch keeps focus on the branch button", () => {
    const { trigger, onBranch } = show();
    fireEvent.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");

    const option = screen.getByRole("button", { name: "feature/limits" });
    option.focus();
    fireEvent.click(option);

    expect(onBranch).toHaveBeenCalledWith("feature/limits");
    expect(document.activeElement).toBe(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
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
