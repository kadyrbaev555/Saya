import { test, expect } from "@playwright/test";
import { register } from "./register";

const police = { name: /102 · Полиция/ };

test("безопасность в начале опроса и быстрый выход", async ({
  page,
  request,
  context,
}) => {
  await register(page, request);
  await page.getByRole("link", { name: /Пройти опрос/ }).click();
  await expect(page.getByRole("link", police)).toHaveCount(0);
  await page
    .getByRole("button", { name: "Мне нужна экстренная помощь сейчас" })
    .click();
  await expect(page.getByRole("link", police)).toHaveAttribute(
    "href",
    "tel:102",
  );
  await page.getByRole("button", { name: "Дома мне небезопасно" }).click();
  await expect(page.getByRole("link", { name: /^111/ })).toBeVisible();
  await page.getByRole("button", { name: "Дальше" }).click();
  for (let i = 0; i < 6; i++)
    await page.getByRole("button", { name: "Пропустить вопрос" }).click();
  await expect(
    page.getByRole("button", { name: /Безопасность Дома мне небезопасно/ }),
  ).toBeVisible();
  await page.getByLabel(/Подтверждаю описание/).check();
  const submitted = page.waitForRequest((req) =>
    req.url().endsWith("/surveys/submissions"),
  );
  await page.getByRole("button", { name: "Сохранить результат" }).click();
  expect((await submitted).postDataJSON().answers).toEqual({
    immediate_threat: false,
    unsafe_at_home: true,
  });
  await expect(
    page.getByRole("heading", { name: "Результат готов" }),
  ).toBeVisible({ timeout: 30000 });
  await expect(page.getByRole("link", police)).toBeVisible();

  // Guidance must not wait for processing.
  const id = page.url().split("/").pop();
  await page.route("**/api/v1/assessments/" + id, (route) =>
    route.fulfill({
      json: { status: "pending", version: 2, directions: ["emergency"] },
    }),
  );
  await page.reload();
  await expect(page.getByText("Подготовка результата…")).toBeVisible();
  await expect(page.getByRole("link", police)).toBeVisible();

  await context.route("https://www.google.com/", (route) =>
    route.fulfill({ body: "Нейтральная страница" }),
  );
  const logout = page.waitForRequest((req) =>
    req.url().endsWith("/auth/logout"),
  );
  await page.getByRole("button", { name: "Быстрый выход" }).click();
  await logout;
  await expect(page).toHaveURL("https://www.google.com/");
  await page.goBack();
  await expect(page).toHaveURL(/\/login$/);
  await expect(
    page.getByRole("heading", { name: "С возвращением" }),
  ).toBeVisible();
});

test("контакты безопасности доступны гостю на узком экране", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto("/support/safety");
  await expect(page.getByRole("link", { name: /^150/ })).toHaveAttribute(
    "href",
    "tel:150",
  );
  await expect(
    page.getByRole("button", { name: "Быстрый выход" }),
  ).toBeInViewport();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});
