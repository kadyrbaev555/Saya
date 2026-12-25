# rest

Контракт backend/contracts/openapi/auth.json дополняется workflow.json. Auth register/confirm и login возвращают access_token,user; браузер получает HttpOnly refresh cookie и csrf_token. GET /auth/csrf восстанавливает CSRF token после перезагрузки; POST refresh/logout требует matching header. Native клиент без Origin отправляет X-Saya-Client:native и получает opaque refresh_token в response для OS secure storage; в refresh/logout передаёт его JSON. Нельзя хранить его в preferences/localStorage.

Все user endpoints защищены Bearer JWT. GET surveys/current — опрос версии 1 для прежних клиентов; POST surveys/submissions → 202 {id,status}; GET assessments/{id} — pending/completed/failed и детерминированные рекомендации. User ID берётся только из JWT, а ownership проверяет сервис. Realtime POST connection-token, subscription-token с {channel}; чужой канал отклоняется. /.well-known/jwks.json — несколько активных/retiring Ed25519 public keys. /health/live, /health/ready — операционные endpoints.

## Регистрация с подтверждением email

Первый POST /api/v1/auth/register принимает full_name, phone (с кодом страны), email и password. После приёма письма SMTP-сервером API возвращает 202 и registration_id. Код из шести цифр действует 10 минут. При повторной отправке через минуту используйте новый registration_id. После пяти неверных попыток потребуется новый код.

POST /api/v1/auth/register/confirm принимает registration_id и code как строки. Успешный ответ 201 создаёт обычную сессию Web или native. Неверный, использованный или просроченный код возвращает 401.

## Опрос о неделе

GET /api/v1/surveys/interview возвращает версию 2 и шесть вопросов с утверждёнными вариантами формулировок. POST /api/v1/surveys/interview/focus принимает topic, ratings и отдельное согласие consent. GET /api/v1/surveys/current по-прежнему обслуживает клиентов версии 1.

POST /api/v1/surveys/submissions принимает saya-week, version=2, свободные responses, подтверждённые ratings (0–4), summary, выбранные needs и question_focus. Пропущенные оценки отсутствуют в карте. GET /api/v1/surveys/latest возвращает id последнего прохождения владельца или пустую строку. По этому id GET /api/v1/assessments/{id} отдаёт summary, ratings, percentage и directions. При неполной шкале percentage равен null, нулевой итог остаётся числом 0.

## Вакансии в Алматы

POST /api/v1/support/vacancies требует авторизованной сессии. Клиент передаёт подтверждённые поисковые слова в text и код города 160 в area. Gateway обращается к https://api.hh.ru/vacancies и возвращает до десяти записей в исходном порядке HeadHunter. Ответ содержит items с полями title, employer и url. Пустой массив означает отсутствие результатов. При ошибке провайдера клиент открывает поиск на hh.kz по тем же параметрам. Для доступа зарегистрированного приложения настройте HH_APP_TOKEN в окружении api-gateway и перезапустите Gateway.

## Weekly follow-up

Authenticated clients read `GET /api/v1/weekly/history`. Use the returned `next_cursor` as `before` to fetch older results. Timestamps are Unix seconds. A zero `next_due` means no follow-up is scheduled. To change Android push consent, send `installation_id` and boolean `enabled` to `POST /api/v1/weekly/device`.

Guest access starts at GET /api/v1/appeals. /mine and /review expose owner and moderator views. Submitting public text requires explicit consent. Private provider tokens and survey summaries are excluded from public responses. Checkout returns a hosted test payment URL. Provider callbacks and all actions are specified in backend/contracts/openapi/workflow.json.

## Безопасность в опросе

В answers опроса saya-week принимаются необязательные immediate_threat и unsafe_at_home. Отсутствие unsafe_at_home означает, что человек не ответил. Они добавляют в начало directions значения emergency и safety. Результат версии 2 имеет статус completed уже при первом чтении. Если дано согласие на внешнюю модель, её рекомендации могут появиться позже с повторным событием assessment.completed.

## Опрос версии 3

GET /api/v1/surveys/interview?version=3 возвращает saya-week версии 3 с массивом scale: пять описаний для оценок 0–4 каждой темы. Без параметра возвращается версия 2. POST submissions для версии 3 дополнительно принимает urgency (today, week, later), support (true, если есть на кого опереться) и priority (одна из пяти тем). Все поля необязательны, в версии 2 они отклоняются.

GET assessments/{id} и weekly/history возвращают needs, упорядоченные по срочности: topic, level (now, week, plan, supported, unknown), reasons, first_step и direction. В версии 3 percentage равен null.

## Помощник опроса

GET /api/v1/surveys/interview/assistant возвращает focus и signals: доступны ли подбор вопросов и разбор текста на этом сервере. Клиенты скрывают недоступные функции.

POST /api/v1/surveys/interview/signals принимает responses, ratings, urgency и consent=true, возвращает items с topic, kind и quote. Ничего не сохраняет. Ошибки: 400 без согласия или с неверными данными, 503 при выключенной функции или сбое провайдера.

## Динамика и обратная связь

В needs добавлены trend (worse, better или пусто) и outcome — отметка человека о предложенной помощи.

POST /api/v1/assessments/{id}/outcomes принимает topic и outcome: helped, partly, no_help, not_tried или пустую строку, которая удаляет отметку. Ответ 204. Ошибка 400 возвращается, если по теме ничего не предлагалось или значение неизвестно, 404 — для чужого результата. Отметки о безопасности не принимаются.

next_due в weekly/history наступает через 3 или 7 дней после последнего результата.

## Каталог помощи

GET /api/v1/support/organizations доступен без входа. kind: housing, jobs, psychologist или social; city: almaty, astana или пусто для общих служб страны. Сначала идут записи города, затем общие. source_date — дата источника, checked_on — день его просмотра, phone_confirmed_on — дата звонка, stale — предупреждение об устаревании.

Роль ADMIN получает все записи через GET /api/v1/support/organizations/review и меняет их запросами POST /api/v1/support/organizations/{id}/confirm, /hide и /show.

## Управление данными

Все запросы требуют входа и касаются только данных владельца.

- GET /api/v1/users/me/export — JSON с полями exported_at, account, surveys и assessments.
- POST /api/v1/assessments/{id}/delete — удаляет опрос и результат. Ответ 204 и для уже удалённого или чужого id; чужие данные не меняются.
- POST /api/v1/surveys/delete — удаляет все опросы, результаты и анкету.
- POST /api/v1/users/me/delete с полем password — удаляет аккаунт. 403 — неверный пароль, 409 — единственный администратор.
