import { test, expect } from "@playwright/test";
import { register } from "./register";

const path = "**/api/v1/surveys/interview/";

test("подсказки по тексту требуют согласия и подтверждения", async ({
  page,
  request,
}) => {
  await register(page, request);
  await page.route(path + "assistant", (route) =>
    route.fulfill({ json: { focus: false, signals: true } }),
  );
  let calls = 0;
  let available = false;
  await page.route(path + "signals", (route) => {
    calls++;
    if (!available) return route.fulfill({ status: 503 });
    return route.fulfill({
      json: {
        items: [
          { topic: "safety", kind: "danger", quote: "муж ударил меня" },
          { topic: "daily", kind: "self_harm", quote: "не хочу жить" },
          { topic: "housing", kind: "today", quote: "завтра суд" },
          { topic: "work", kind: "week", quote: "договор до пятницы" },
          { topic: "expenses", kind: "difficulty", quote: "не хватает" },
        ],
      },
    });
  });
  const press = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();
  await page.getByRole("link", { name: /Пройти опрос/ }).click();
  await press("Пропустить вопрос");
  await expect(page.getByLabel(/для подбора вопроса/)).toHaveCount(0);
  await page.getByLabel("Ваш ответ").fill("Всё хорошо, но завтра суд");
  await press("Жильё стабильное");
  await press("Дальше");
  for (let i = 0; i < 5; i++) await press("Пропустить вопрос");

  const check = page.getByRole("button", { name: "Проверить текст" });
  await expect(check).toBeDisabled();
  await page.getByLabel(/Разрешаю один раз передать текст/).check();
  expect(calls).toBe(0);
  await check.click();
  await expect(page.getByText(/Проверка недоступна/)).toBeVisible();
  available = true;
  const sent = page.waitForRequest((r) => r.url().endsWith("/signals"));
  await check.click();
  expect((await sent).postDataJSON()).toEqual({
    responses: { housing: "Всё хорошо, но завтра суд" },
    ratings: { housing: 4 },
    urgency: {},
    consent: true,
  });

  // Contacts appear at once, while the answers wait for the person.
  await expect(page.getByRole("link", { name: /^150/ })).toBeVisible();
  const housing = page.getByRole("button", { name: /^Жильё Жильё стабильное/ });
  await expect(housing).not.toContainText("Сегодня");
  const card = (quote: string) =>
    page.locator(".history-entry").filter({ hasText: quote });
  await card("завтра суд").getByRole("button", { name: "Да" }).click();
  await expect(housing).toContainText("Сегодня");
  await card("договор до пятницы").getByRole("button", { name: "Нет" }).click();
  await card("муж ударил").getByRole("button", { name: "Да" }).click();
  await expect(
    page.getByRole("button", { name: "Безопасность Дома мне небезопасно" }),
  ).toBeVisible();
  await card("не хочу жить").getByRole("button", { name: "Да" }).click();
  await expect(page.locator(".history-entry")).toHaveCount(1);
  await card("не хватает").getByRole("button", { name: "Уточнить" }).click();
  await press("Хватает только на самое срочное");
  for (let i = 0; i < 4; i++) await press("Дальше");
  await press("Проверить ответы");

  await page.getByLabel(/Подтверждаю описание/).check();
  const submitted = page.waitForRequest((r) =>
    r.url().endsWith("/surveys/submissions"),
  );
  await press("Сохранить результат");
  const payload = (await submitted).postDataJSON();
  expect(payload.ratings).toEqual({ housing: 4, expenses: 1 });
  expect(payload.urgency).toEqual({ housing: "today", daily: "today" });
  expect(payload.answers.unsafe_at_home).toBe(true);
  expect(payload.external_llm_consent).toBe(false);
  await expect(page.getByRole("article").first()).toContainText("Нужно сейчас");
});

test("ответ модели проходит через сервер", async ({ page, request }) => {
  test.skip(!process.env.SAYA_TEST_TEXT_ANALYSIS, "Нужен стенд с моделью");
  await register(page, request);
  await page.getByRole("link", { name: /Пройти опрос/ }).click();
  await page.getByRole("button", { name: "Пропустить вопрос" }).click();
  await page.getByLabel("Ваш ответ").fill("Неделя обычная, но завтра суд.");
  for (let i = 0; i < 6; i++)
    await page.getByRole("button", { name: /^(Дальше|Проверить)/ }).click();
  await page.getByLabel(/Разрешаю один раз передать текст/).check();
  await page.getByRole("button", { name: "Проверить текст" }).click();
  await expect(page.getByText("Вы написали: «завтра суд»")).toBeVisible();
  await expect(page.locator(".history-entry")).toHaveCount(1);
});
