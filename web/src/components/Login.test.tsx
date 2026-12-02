// @vitest-environment jsdom
import { afterEach, describe, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { api, ApiRequestError, type User } from "../api/client";
import { Login } from "./Login";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const anna: User = { login: "anna", name: "Анна", email: "anna@example.com", role: "editor" };

function show(onSignedIn = vi.fn()) {
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <Login onSignedIn={onSignedIn} />
    </QueryClientProvider>,
  );
  fireEvent.change(screen.getByLabelText("Логин"), { target: { value: " anna " } });
  fireEvent.change(screen.getByLabelText("Пароль"), { target: { value: "pass word" } });
  return onSignedIn;
}

describe("Login", () => {
  test("signs in with the typed credentials", async () => {
    const login = vi.spyOn(api, "login").mockResolvedValue(anna);
    const onSignedIn = show();

    fireEvent.click(screen.getByRole("button", { name: "Войти" }));

    await waitFor(() => expect(onSignedIn).toHaveBeenCalledWith(anna, undefined, undefined, expect.anything()));
    expect(login).toHaveBeenCalledWith("anna", "pass word");
  });

  test("wrong password shows a message and keeps the form", async () => {
    vi.spyOn(api, "login").mockRejectedValue(
      new ApiRequestError(401, { code: "INVALID_CREDENTIALS", message: "wrong login or password" }),
    );
    const onSignedIn = show();

    fireEvent.click(screen.getByRole("button", { name: "Войти" }));

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", "Неверный логин или пароль.");
    expect(onSignedIn).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Войти" })).toHaveProperty("disabled", false);
  });

  test("button is disabled while signing in", async () => {
    vi.spyOn(api, "login").mockReturnValue(new Promise(() => {}));
    show();

    fireEvent.click(screen.getByRole("button", { name: "Войти" }));

    expect(await screen.findByRole("button", { name: "Вход…" })).toHaveProperty("disabled", true);
  });
});
