import { readFile } from "node:fs/promises";
import { test, expect, type Page } from "@playwright/test";
import { register } from "./register";

async function survey(page: Page) {
  await page.goto("/survey");
  const press = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await press("Пропустить вопрос");
  await press("Ночевать негде");
  await press("Дальше");
  for (let i = 0; i < 5; i++) await press("Пропустить вопрос");
  await page.getByLabel(/сохранить ответы в SAYA на год/).check();
  await press("Сохранить результат");
  await expect(page).toHaveURL(/\/assessment\//);
  return page.url();
}

test("человек скачивает данные, удаляет опросы и аккаунт", async ({
  page,
  request,
}) => {
  test.setTimeout(90_000);
  const { email, password } = await register(page, request);
  const first = await survey(page);
  await survey(page);

  await page.goto("/history");
  const entries = page.getByRole("article");
  await expect(entries).toHaveCount(2);
  await entries.last().getByRole("button", { name: "Удалить" }).click();
  await entries.last().getByRole("button", { name: "Отмена" }).click();
  await expect(entries).toHaveCount(2);
  await page.route("**/delete", (route) => route.fulfill({ status: 503 }));
  await entries.last().getByRole("button", { name: "Удалить" }).click();
  await entries.last().getByRole("button", { name: "Да, удалить" }).click();
  await expect(entries.last().getByRole("alert")).toBeVisible();
  await page.unroute("**/delete");
  await entries.last().getByRole("button", { name: "Да, удалить" }).click();
  await expect(entries).toHaveCount(1);
  expect(
    await entries
      .getByRole("link", { name: "Открыть результат" })
      .getAttribute("href"),
  ).not.toBe(new URL(first).pathname);

  await page.goto("/profile");
  await page.getByRole("link", { name: "Мои данные" }).click();
  const [file] = await Promise.all([
    page.waitForEvent("download"),
    page.getByRole("button", { name: "Скачать мои данные" }).click(),
  ]);
  expect(file.suggestedFilename()).toBe("saya-data.json");
  const data = JSON.parse(await readFile(await file.path(), "utf8"));
  expect(data.account.email).toBe(email);
  expect(data.surveys).toHaveLength(1);
  expect(data.assessments.results).toHaveLength(1);

  await page.setViewportSize({ width: 320, height: 800 });
  await page.getByRole("button", { name: "Удалить все опросы" }).click();
  await page.getByRole("button", { name: "Да, удалить все опросы" }).click();
  await expect(page.getByText("Опросы и результаты удалены.")).toBeVisible();

  await page.getByRole("button", { name: "Удалить аккаунт" }).click();
  await page.getByLabel("Пароль", { exact: true }).fill("wrong password");
  await page.getByRole("button", { name: "Удалить аккаунт навсегда" }).click();
  await expect(page.getByRole("alert")).toHaveText("Пароль не подошёл.");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.getByLabel("Пароль", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Удалить аккаунт навсегда" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByText("Аккаунт удалён.")).toBeVisible();
  await page.getByLabel("Электронная почта").fill(email);
  await page.getByLabel("Пароль", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText("Проверьте почту и пароль.");
  await page.goto("/history");
  await expect(page).toHaveURL(/\/login$/);
});
