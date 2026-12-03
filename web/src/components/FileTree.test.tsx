// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { buildTree } from "../tree";
import { FileTree } from "./FileTree";

afterEach(cleanup);

test("folders report expanded state and the open file is marked current", () => {
  const onOpen = vi.fn();
  render(<FileTree nodes={buildTree(["specs/a.md", "specs/b.md"])} activePath="specs/a.md" onOpen={onOpen} />);

  const folder = screen.getByRole("button", { name: "specs" });
  expect(folder.getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByRole("button", { name: "a.md" }).getAttribute("aria-current")).toBe("page");
  expect(screen.getByRole("button", { name: "b.md" }).getAttribute("aria-current")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "b.md" }));
  expect(onOpen).toHaveBeenCalledWith("specs/b.md");

  fireEvent.click(folder);
  expect(folder.getAttribute("aria-expanded")).toBe("false");
  expect(screen.queryByRole("button", { name: "a.md" })).toBeNull();
});

test("a file with uncommitted changes is marked, also for screen readers", () => {
  render(
    <FileTree nodes={buildTree(["a.md", "b.md"])} activePath={null} modified={new Set(["a.md"])} onOpen={vi.fn()} />,
  );

  expect(screen.getByRole("button", { name: /^a\.md\s*, изменён$/ })).toBeTruthy();
  expect(screen.getByRole("button", { name: "b.md" })).toBeTruthy();
});
