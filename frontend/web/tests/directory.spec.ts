import { test, expect } from "@playwright/test";
import { register } from "./register";

test("каталог показывает помощь по городу и переживает сбой", async ({
  page,
  request,
}) => {
  await register(page, request);
  await page.goto("/support/housing");
  const entries = page.getByRole("article");
  const pana = entries.filter({ hasText: "Пана" });
  await expect(pana).toContainText("ул. Дундича, 2Б");
  await expect(
    pana.getByRole("link", { name: "+7 727 251-37-68" }),
  ).toHaveAttribute("href", "tel:+77272513768");
  await page.getByLabel("Город", { exact: true }).selectOption("astana");
  await expect(entries.filter({ hasText: "Демеу" })).toBeVisible();
  await expect(pana).toHaveCount(0);
  await page.getByLabel("Город", { exact: true }).selectOption("");
  await expect(
    page.getByText(/проверенных организаций пока нет/),
  ).toBeVisible();

  await page.goto("/support/social");
  await expect(
    entries.filter({ hasText: "Министерства юстиции" }),
  ).toContainText("Данные могли устареть");
  await page.setViewportSize({ width: 320, height: 800 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.goto("/catalogue/review");
  await expect(page).toHaveURL(/\/profile$/);

  await page.route("**/support/organizations?*", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.goto("/support/jobs");
  await expect(page.getByRole("alert")).toContainText("1414");
  await page.unroute("**/support/organizations?*");
  await page.getByRole("button", { name: "Повторить" }).click();
  await expect(entries.filter({ hasText: "пр. Достык, 85" })).toBeVisible();
});

test("модератор отмечает звонок и скрывает запись", async ({ page }) => {
  const email = process.env.SAYA_TEST_ADMIN_EMAIL;
  const password = process.env.SAYA_TEST_ADMIN_PASSWORD;
  test.skip(!email || !password, "Нужен тестовый модератор");
  await page.goto("/login");
  await page.getByLabel("Электронная почта").fill(email!);
  await page.getByLabel("Пароль", { exact: true }).fill(password!);
  await page.getByRole("button", { name: "Войти" }).click();
  await page.getByRole("link", { name: "Профиль", exact: true }).click();
  await page.getByRole("link", { name: "Проверка каталога" }).click();
  const entry = page.getByRole("article").filter({ hasText: "Добрые дела" });
  await expect(entry).toContainText("Звонком не проверено");
  await entry.getByRole("button", { name: "Дозвонился" }).click();
  await expect(entry).toContainText("Проверено звонком");
  await entry.getByRole("button", { name: "Скрыть" }).click();
  await expect(entry.getByText("Скрыто")).toBeVisible();

  await page.goto("/support/social");
  await expect(page.getByRole("article").first()).toBeVisible();
  const listed = page.getByRole("article").filter({ hasText: "Добрые дела" });
  await expect(listed).toHaveCount(0);
  await page.goto("/catalogue/review");
  await entry.getByRole("button", { name: "Показывать" }).click();
  await expect(entry.getByText("Скрыто")).toHaveCount(0);
  await page.goto("/support/social");
  await expect(listed).toContainText("Проверено звонком");
});
