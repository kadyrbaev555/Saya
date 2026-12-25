# SAYA v1.3
Go код только в backend/. Основной веб-клиент React/TypeScript/Vite находится в frontend/web/. Порядок платформ: сначала веб-версия, затем перенос на iOS и Android. Flutter в frontend/saya-app/ заморожен: новые функции туда не добавлять, удалить после завершения переноса. Сервисы имеют отдельные go.mod; workspace backend/go.work. Контракты backend/contracts/, инфраструктура backend/infrastructure/, Compose backend/deployments/local/compose.yaml.
Согласованный стек: Go/Gin/sqlx/PostgreSQL/Goose/gRPC/RabbitMQ/Redis/Centrifugo, React/TypeScript/Vite. Не добавлять ORM, OpenTelemetry, Kubernetes, NATS или CI/CD.
Domain независим от инфраструктуры. Gateway не содержит бизнес-логику. Сервисы не читают чужие БД. Ownership проверяется бизнес-сервисом.
Не логировать пароли, токены, ответы опросов. Не передавать чувствительные данные LLM без отдельного согласия. Нет камеры, диагнозов, автоматических экстренных действий.
Проверять изменённую функциональность и обновлять docs/development/current-status.md. Не заменять обязательную функцию фиктивной реализацией. Не менять структуру без обоснования. Не выдавать непроверенное за завершённое.
