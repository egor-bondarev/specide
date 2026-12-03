// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { api } from "./api/client";
import { App } from "./App";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

test("logout returns to the login screen without a reload", async () => {
  vi.spyOn(api, "me").mockResolvedValue({ login: "anna", name: "Анна", email: "anna@example.com", role: "editor" });
  vi.spyOn(api, "listBranches").mockResolvedValue({ defaultBranch: "main", branches: [{ name: "main", commit: "a" }] });
  vi.spyOn(api, "listFiles").mockResolvedValue({ branch: "main", commit: "a", files: [] });
  const logout = vi.spyOn(api, "logout").mockResolvedValue(undefined);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <App />
    </QueryClientProvider>,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Выйти" }));

  expect(await screen.findByRole("button", { name: "Войти" })).toBeTruthy();
  expect(logout).toHaveBeenCalledOnce();

  // The next user does not start from the previous user's cached workspace.
  vi.spyOn(api, "login").mockResolvedValue({ login: "boris", name: "Борис", email: "b@example.com", role: "viewer" });
  fireEvent.change(screen.getByLabelText("Логин"), { target: { value: "boris" } });
  fireEvent.change(screen.getByLabelText("Пароль"), { target: { value: "pass-word" } });
  vi.mocked(api.listBranches).mockReturnValueOnce(new Promise(() => {}));
  expect(client.getQueryData(["branches"])).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Войти" }));

  expect(await screen.findByText("Борис")).toBeTruthy();
  // With anna's cached branches kept, the branch button would be enabled before the refetch finishes.
  expect(screen.getByRole("button", { name: "main" })).toHaveProperty("disabled", true);
});
