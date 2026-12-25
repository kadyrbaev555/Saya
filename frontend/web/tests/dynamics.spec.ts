import { test, expect } from "@playwright/test";
import { register } from "./register";

test("отметка о помощи сохраняется, изменения видны в результате", async ({
  page,
  request,
}) => {
  await register(page, request);
  await page.getByRole("link", { name: /Пройти опрос/ }).click();
  const press = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await press("Пропустить вопрос");
  await press("Ночевать негде");
  await press("Дальше");
  for (let i = 0; i < 5; i++) await press("Пропустить вопрос");
  await page.getByLabel(/Подтверждаю описание/).check();
  await press("Сохранить результат");

  const card = page.getByRole("article").filter({ hasText: "Жильё" });
  const option = (name: string) =>
    card.getByRole("button", { name, exact: true });
  await option("Не помогло").click();
  await expect(option("Не помогло")).toHaveAttribute("aria-pressed", "true");
  await page.reload();
  await expect(option("Не помогло")).toHaveAttribute("aria-pressed", "true");
  await option("Помогло").click();
  await expect(option("Помогло")).toHaveAttribute("aria-pressed", "true");
  await expect(option("Не помогло")).toHaveAttribute("aria-pressed", "false");
  await option("Помогло").click();
  await expect(option("Помогло")).toHaveAttribute("aria-pressed", "false");

  // A failed request must not look saved.
  await page.route("**/outcomes", (route) => route.fulfill({ status: 503 }));
  await option("Частично").click();
  await expect(card.getByRole("alert")).toBeVisible();
  await expect(option("Частично")).toHaveAttribute("aria-pressed", "false");
  await page.unroute("**/outcomes");

  // The follow-up is due and the report is still missing.
  await page.route("**/api/v1/weekly/history*", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    await route.fulfill({
      response,
      json: { ...json, reminder_due: true, next_due: 1 },
    });
  });
  await page.goto("/history");
  await page.getByRole("link", { name: /Сначала отметьте/ }).click();

  const id = page.url().split("/").pop();
  await page.route("**/api/v1/assessments/" + id, async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.needs[0].trend = "worse";
    await route.fulfill({ response, json });
  });
  await page.reload();
  await expect(card).toContainText("Нужно сейчас · стало труднее");
});
