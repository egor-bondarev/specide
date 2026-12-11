import { expect, type Page } from "@playwright/test";

export async function signIn(page: Page, login: string) {
  await page.goto("/");
  await page.getByLabel("Логин").fill(login);
  await page.getByLabel("Пароль").fill(process.env.E2E_PASSWORD!);
  await page.getByRole("button", { name: "Войти" }).click();
  await expect(page.getByRole("button", { name: "Выйти" })).toBeVisible();
}
