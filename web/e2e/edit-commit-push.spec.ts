import { execFileSync } from "node:child_process";
import { expect, test, type Page } from "@playwright/test";

test.use({ baseURL: process.env.E2E_BASE_URL });

const remote = (...args: string[]) =>
  execFileSync("git", ["--git-dir", process.env.E2E_REMOTE!, ...args], {
    encoding: "utf8",
    env: { ...process.env, GIT_CONFIG_GLOBAL: "/dev/null" },
  }).trim();

async function signIn(page: Page, login: string) {
  await page.goto("/");
  await page.getByLabel("Логин").fill(login);
  await page.getByLabel("Пароль").fill(process.env.E2E_PASSWORD!);
  await page.getByRole("button", { name: "Войти" }).click();
  await expect(page.getByRole("button", { name: "Выйти" })).toBeVisible();
}

const openRefunds = (page: Page) => page.getByRole("list", { name: "Файлы" }).getByRole("button", { name: /refunds\.md/ }).click();

test.describe.serial("правка → коммит → push", () => {
  test("редактор правит спеку в Markdown, коммитит и отправляет её в remote", async ({ page }) => {
    await signIn(page, "anna");
    await openRefunds(page);
    await page.getByRole("group", { name: "Режим" }).getByRole("button", { name: "Markdown" }).click();
    await page.getByRole("textbox", { name: "Исходник refunds.md" }).fill("# Refunds\n\nВозврат в течение 30 дней.\n");
    await page.getByRole("button", { name: "Сохранить" }).click();
    await expect(page.getByText("Сохранено, ещё не в коммите")).toBeVisible();

    await page.getByRole("navigation", { name: "Панели" }).getByRole("button", { name: "Изменения" }).click();
    await page.getByLabel("Сообщение коммита").fill("Extend refund period");
    await page.getByRole("button", { name: "Сделать коммит (1)" }).click();
    await expect(page.getByRole("status")).toContainText("создан в ветке main");
    await expect(page.getByText("Не отправлено: 1. Можно получить: 0.")).toBeVisible();

    await page.getByRole("button", { name: "Отправить" }).click();
    await expect(page.getByText("Ветка main отправлена.")).toBeVisible();
    expect(remote("log", "-1", "--format=%an|%cn|%s", "main")).toBe("Анна Петрова|Spec IDE|Extend refund period");
    expect(remote("show", "main:specs/payments/refunds.md")).toBe("# Refunds\n\nВозврат в течение 30 дней.");
  });

  test("читатель видит отправленную правку и не может править", async ({ page }) => {
    await signIn(page, "ivan");
    await openRefunds(page);

    await expect(page.getByText("Возврат в течение 30 дней.")).toBeVisible();
    await expect(page.getByText("Только чтение")).toBeVisible();
    await expect(page.getByRole("button", { name: "Сохранить" })).toHaveCount(0);
    await expect(page.getByRole("navigation", { name: "Панели" }).getByRole("button")).toHaveCount(0);
  });
});
