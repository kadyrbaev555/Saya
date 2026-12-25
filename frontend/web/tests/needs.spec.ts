import { test, expect } from "@playwright/test";
import { register } from "./register";

test("сроки, приоритет и объяснение результата", async ({ page, request }) => {
  await register(page, request);
  await page.getByRole("link", { name: /Пройти опрос/ }).click();
  const press = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await press("Пропустить вопрос");

  // A good week with a problem ahead still gets a deadline.
  await press("Жильё стабильное");
  await expect(page.getByText("Когда это нужно решить?")).toHaveCount(0);
  await page.getByLabel("В ближайшие дни может стать хуже").check();
  await press("Сегодня");
  await page.getByText("Есть ли на кого опереться?").scrollIntoViewIfNeeded();
  await press("Нет");
  await press("Дальше");

  // Details disappear together with the difficulty.
  await press("Не хватает на еду или лекарства");
  await press("Сегодня");
  await press("Хватает с запасом");
  await press("Дальше");

  await press("Доход случайный");
  await press("Дальше");
  await press("Пропустить вопрос");
  await press("Справляюсь с большим трудом");
  await press("Дальше");
  await press("Работа");
  await press("Проверить ответы");
  await expect(
    page.getByRole("button", { name: /^Жильё Жильё стабильное · Сегодня/ }),
  ).toBeVisible();
  await page.getByLabel(/Подтверждаю описание/).check();
  const submitted = page.waitForRequest((req) =>
    req.url().endsWith("/surveys/submissions"),
  );
  await press("Сохранить результат");
  const payload = (await submitted).postDataJSON();
  expect(payload.ratings).toEqual({
    housing: 4,
    expenses: 4,
    work: 1,
    daily: 1,
  });
  expect(payload.urgency).toEqual({ housing: "today" });
  expect(payload.support).toEqual({ housing: false });
  expect(payload.priority).toBe("work");
  const cards = page.getByRole("article");
  await expect(cards).toHaveCount(3);
  await expect(cards.nth(0)).toContainText("Жильё");
  await expect(cards.nth(0)).toContainText("Нужно сейчас");
  await expect(cards.nth(1)).toContainText("Работа");
  await expect(cards.nth(2)).toContainText("Повседневные дела");
  await expect(page.getByText("Базовые расходы · Опора есть")).toBeVisible();
  await expect(page.getByText("Общение · Мало данных")).toBeVisible();
  await cards.nth(1).getByRole("link", { name: "Поиск работы" }).click();
  await expect(page.getByLabel("Навыки или профессия")).toBeVisible();
  await page.goto("/history");
  await expect(page.getByText("Жильё · Нужно сейчас")).toBeVisible();
});

test("прежний результат открывается в исходном виде", async ({
  page,
  request,
}) => {
  await register(page, request);
  const id = "11111111-1111-4111-8111-111111111111";
  await page.route("**/api/v1/assessments/" + id, (route) =>
    route.fulfill({
      json: {
        status: "completed",
        version: 2,
        percentage: 50,
        ratings: { housing: 1 },
        directions: ["housing"],
        needs: [],
      },
    }),
  );
  await page.goto("/assessment/" + id);
  await expect(page.getByText("Моя оценка недели — 50%")).toBeVisible();
  await expect(page.getByText("Жильё · 1/4")).toBeVisible();
  await expect(page.getByText("Направления поддержки")).toBeVisible();
});

test("мало ответов: приоритет учтён, опасность не теряется", async ({
  page,
  request,
}) => {
  await register(page, request);
  const press = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await page.goto("/survey");
  for (let i = 0; i < 6; i++) await press("Пропустить вопрос");
  await press("Работа");
  await press("Проверить ответы");
  await page.getByLabel(/Подтверждаю описание/).check();
  await press("Сохранить результат");
  const card = page.getByRole("article").filter({ hasText: "Работа" });
  await expect(card).toContainText("Можно планировать");
  await card.getByText("Почему так").click();
  await expect(card).toContainText("Вы выбрали это первым");

  await page.goto("/survey");
  await press("Дома мне небезопасно");
  await press("Дальше");
  for (let i = 0; i < 6; i++) await press("Пропустить вопрос");
  await page.getByLabel(/Подтверждаю описание/).check();
  await press("Сохранить результат");
  await expect(
    page.getByRole("heading", { name: "Сначала безопасность" }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Подсказать пока нечего" }),
  ).toBeVisible();
  await expect(page.getByText("Срочных потребностей не видно")).toHaveCount(0);

  await page.goto("/assessment/" + crypto.randomUUID());
  await expect(
    page.getByRole("heading", { name: "Результата нет" }),
  ).toBeVisible();
});
