import { expect, test } from "@playwright/test";
import { signIn } from "./helpers";

test.use({ baseURL: process.env.E2E_BASE_URL });

test("правка в визуальном режиме видна в Markdown и в сравнении, откат возвращает файл", async ({ page }) => {
  await signIn(page, "anna");
  await page.getByRole("list", { name: "Файлы" }).getByRole("button", { name: /README\.md/ }).click();
  const modes = page.getByRole("group", { name: "Режим" });

  await expect(modes.getByRole("button", { name: "Визуальный" })).toHaveAttribute("aria-pressed", "true");
  const doc = page.locator(".doc");
  await expect(doc.getByRole("heading", { name: "Specs" })).toBeVisible();
  await doc.getByText("Спецификации платежей.").click();
  await page.keyboard.press("End");
  await page.keyboard.type(" Дополнено.");
  await expect(page.getByText("Есть несохранённые правки")).toBeVisible();

  await modes.getByRole("button", { name: "Markdown" }).click();
  const source = page.getByRole("textbox", { name: "Исходник README.md" });
  await expect(source).toHaveValue("# Specs\n\nСпецификации платежей. Дополнено.\n");
  await page.keyboard.press("ControlOrMeta+s");
  await expect(page.getByText("Сохранено, ещё не в коммите")).toBeVisible();

  await modes.getByRole("button", { name: "Сравнение" }).click();
  const diff = page.getByLabel("Изменения в README.md");
  await expect(diff.locator(".dl.add")).toHaveText(/Спецификации платежей\. Дополнено\./);
  await expect(diff.locator(".dl.del")).toHaveText(/Спецификации платежей\.$/);

  page.once("dialog", (d) => void d.accept());
  await page.getByRole("button", { name: "Откатить" }).click();
  await expect(page.getByText("С последнего коммита файл не менялся.")).toBeVisible();
  await expect(page.getByText("Сохранено, ещё не в коммите")).toHaveCount(0);
});
