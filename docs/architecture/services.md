# services

Реализованы Gateway (REST/JWT/middleware), Auth (Argon2id/JWT/rotation/CSRF transport), Survey (версионированный demo и согласие/idempotency), Assessment (типизированный Survey Signal, правила, result/notification persistence), AI (Rabbit consumer, mock и HTTPS adapter).

Support Service хранит каталог организаций в базе saya_support: виды помощи, город, контакты, условия, источник и даты проверок. Карточки публичные, управление доступно роли ADMIN через Gateway. Сервис не получает ответы опросов и данные людей. Реальный кризисный центр не заявлен.
