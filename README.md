# Library Management API

REST API для управления библиотекой на Go: книги, читатели, выдача и возврат книг, статистика, пользователи с JWT-аутентификацией.

Вторая версия проекта: данные хранятся в **PostgreSQL**, выдача и возврат выполняются в **транзакциях**, доступ к API защищён **JWT** с ролями `USER` и `ADMIN`. Вся функциональность и все 19 endpoints первой части сохранены, добавлено ещё 5.

- HTTP: стандартная библиотека (`net/http`, `http.ServeMux`), без веб-фреймворков.
- База данных: `database/sql` + драйвер `pgx` (через `pgx/v5/stdlib`), запросы на чистом SQL, без ORM.
- Безопасность: пароли хешируются bcrypt (`golang.org/x/crypto/bcrypt`), токены — JWT HS256 (`github.com/golang-jwt/jwt/v5`).

## Содержание

- [Быстрый старт](#быстрый-старт)
- [Настройка PostgreSQL](#настройка-postgresql)
- [Создание администратора](#создание-администратора)
- [Получение JWT и запрос к защищённому API](#получение-jwt-и-запрос-к-защищённому-api)
- [Архитектура](#архитектура)
- [Транзакции и конкурентный доступ](#транзакции-и-конкурентный-доступ)
- [Формат ответа и HTTP-коды](#формат-ответа-и-http-коды)
- [Endpoints и права доступа](#endpoints-и-права-доступа)
- [Бизнес-правила](#бизнес-правила)
- [Безопасность](#безопасность)
- [Тесты](#тесты)
- [Где используются механизмы Go](#где-используются-механизмы-go)
- [Результаты 20 сценариев](#результаты-20-сценариев)

## Быстрый старт

Нужны Go 1.22+ и Docker (или установленный PostgreSQL, см. ниже).

```bash
# 1. Настройки: скопировать пример и задать пароль БД и секрет JWT
cp .env.example .env            # PowerShell: Copy-Item .env.example .env

# 2. Поднять PostgreSQL (таблицы создаются из migrations/001_init.sql)
docker compose up -d

# 3. Запустить API на http://localhost:8080
go run ./cmd/server
```

Проверки проекта:

```bash
go build ./...
go vet ./...
go test ./...
```

При первом запуске пустая база заполняется демо-данными (3 книги, 2 читателя, 3 выдачи); отключается через `SEED_DEMO=false`.

### Переменные окружения

Приложение читает переменные окружения; если рядом лежит файл `.env`, значения берутся из него (уже заданные переменные окружения имеют приоритет). Docker Compose читает тот же `.env`.

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` | адрес PostgreSQL |
| `DB_USER`, `DB_PASSWORD`, `DB_NAME` | `library` | учётные данные и имя базы |
| `DB_SSLMODE` | `disable` | режим SSL |
| `JWT_SECRET` | — (обязателен, ≥ 32 символов) | секрет подписи JWT |
| `JWT_TTL` | `24h` | срок действия токена |
| `SEED_DEMO` | `true` | заполнить пустую базу демо-данными |

Если порт 5432 уже занят другим PostgreSQL, укажите в `.env` другой, например `DB_PORT=5433`: и контейнер, и приложение возьмут его оттуда.

## Настройка PostgreSQL

**Вариант 1 — Docker (рекомендуется).** `docker compose up -d` запускает PostgreSQL 17, создаёт пользователя и базу из переменных `.env` и выполняет `migrations/001_init.sql`. Данные хранятся в томе `pgdata` и переживают перезапуск контейнера. Полный сброс базы: `docker compose down -v`.

**Вариант 2 — свой PostgreSQL.** Создайте пользователя и базу, затем выполните SQL-скрипт:

```sql
CREATE USER library WITH PASSWORD 'library';
CREATE DATABASE library OWNER library;
```

```bash
psql -U library -d library -f migrations/001_init.sql
```

Скрипт идемпотентен (`CREATE TABLE IF NOT EXISTS`), и приложение само выполняет его при запуске, поэтому структура базы всегда актуальна.

### Схема базы данных

| Таблица | Поля | Ограничения |
|---|---|---|
| `books` | `id`, `title`, `author`, `year`, `genre`, `total_copies`, `available_copies` | PK; `NOT NULL`; `CHECK` year ≥ 1, total ≥ 1, 0 ≤ available ≤ total |
| `readers` | `id`, `first_name`, `last_name`, `email`, `age`, `is_active` | PK; `UNIQUE (email)`; `CHECK` age 6–120 |
| `loans` | `id`, `book_id`, `reader_id`, `borrowed_at`, `due_date`, `returned_at`, `is_returned` | PK; FK → `books`, `readers`; `CHECK` due_date > borrowed_at, `is_returned` согласован с `returned_at` |
| `users` | `id`, `username`, `email`, `password_hash`, `role`, `created_at` | PK; `UNIQUE (username)`, `UNIQUE (email)`; `CHECK role IN ('USER','ADMIN')` |

Ограничения в базе — вторая линия защиты: даже при ошибке в коде `available_copies` не станет отрицательным, а email не повторится.

## Создание администратора

Через публичную регистрацию пользователь всегда получает роль `USER`. Роль `ADMIN` назначается отдельно — SQL-скриптом `scripts/make_admin.sql`:

```bash
# 1. Зарегистрировать пользователя
curl -X POST localhost:8080/api/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","email":"admin@example.com","password":"admin-pass-123"}'

# 2. Назначить ему роль ADMIN
docker exec -i library-postgres psql -U library -d library \
  -v email=admin@example.com < scripts/make_admin.sql
```

В PowerShell второй шаг: `Get-Content scripts/make_admin.sql | docker exec -i library-postgres psql -U library -d library -v email=admin@example.com`.

После смены роли нужно войти заново: роль записывается в токен при входе.

## Получение JWT и запрос к защищённому API

```bash
# Вход — в ответе result.token
curl -X POST localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"admin-pass-123"}'
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9…",
    "tokenType": "Bearer",
    "expiresAt": "2026-12-05T17:38:29+05:00",
    "user": { "id": 3, "username": "admin", "email": "admin@example.com", "role": "ADMIN", "createdAt": "…" }
  },
  "errorCode": null,
  "errorMessage": null
}
```

Токен передаётся в заголовке `Authorization`:

```bash
TOKEN="<значение result.token>"

curl localhost:8080/api/statistics -H "Authorization: Bearer $TOKEN"

curl -X POST localhost:8080/api/books \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"title":"Dune","author":"Frank Herbert","year":1965,"genre":"Sci-Fi","totalCopies":4}'
```

Токен содержит ID пользователя (`sub`), роль (`role`), время выпуска (`iat`) и срок действия (`exp`).

В Windows PowerShell `curl` — псевдоним `Invoke-WebRequest`, поэтому используйте `curl.exe`, Git Bash или Postman.

## Архитектура

```
library-management-api/
├── cmd/server/
│   ├── main.go              — конфигурация, подключение к БД, сборка слоёв, запуск и плавная остановка
│   └── seed.go              — демо-данные для пустой базы
├── internal/
│   ├── config/              — чтение переменных окружения и .env
│   ├── database/postgres.go — пул соединений, ожидание БД при старте, миграция
│   ├── repository/          — все SQL-запросы: books, readers, loans, users, статистика; транзакции
│   ├── services/            — бизнес-правила, валидация, регистрация и вход
│   ├── auth/                — выпуск и проверка JWT, данные пользователя в context
│   ├── handlers/            — HTTP-обработчики: разбор запроса → сервис → ответ
│   ├── middleware/          — logging, recover, authentication (JWT → 401), authorization (роль → 403)
│   ├── router/router.go     — публичные и защищённые маршруты, 404 и 405
│   ├── response/            — единый формат ответа, централизованная обработка ошибок
│   ├── apperror/            — типизированные ошибки бизнес-логики
│   └── models/              — Book, Reader, Loan, User
├── migrations/001_init.sql  — структура базы данных
├── scripts/make_admin.sql   — назначение роли ADMIN
├── docker-compose.yml
└── .env.example
```

Путь запроса:

```
HTTP-запрос
   ↓
Logging → Recover                       — лог каждого запроса, panic → 500
   ↓
http.ServeMux                           — выбор маршрута по методу и пути
   ↓
Authenticate → RequireRole              — только для защищённых маршрутов: 401 / 403
   ↓
handlers                                — path/query-параметры, JSON, вызов сервиса
   ↓
services                                — валидация, бизнес-правила, границы транзакций
   ↓
repository                              — параметризованный SQL через database/sql
   ↓
PostgreSQL
```

Принципы:

- **Обработчики не выполняют SQL.** SQL есть только в `repository`, бизнес-правила — только в `services`.
- **Сервисы не знают про HTTP.** Они возвращают `apperror.AppError` с видом ошибки, а `response.FromError` превращает его в 400 / 401 / 403 / 404 / 409 / 503. Любая другая ошибка — 500 без подробностей для клиента.
- **Один код для транзакции и без неё.** Репозитории работают через интерфейс `DBTX`, который реализуют и `*sql.DB`, и `*sql.Tx`. `Store.WithTx` открывает транзакцию и передаёт в функцию набор репозиториев, работающих внутри неё.
- **У каждого запроса есть таймаут.** `context.Context` запроса передаётся до репозитория, где на каждый SQL-запрос ставится `context.WithTimeout` (5 с). Если клиент оборвал соединение, запрос к базе тоже отменяется.
- **Недоступная база — 503, а не 500.** Ошибки подключения распознаются в `repository.translate`.

## Транзакции и конкурентный доступ

Выдача книги (`LoanService.Create`) выполняется в одной транзакции:

```
BEGIN
  SELECT … FROM books   WHERE id = $1 FOR UPDATE   -- книга есть? блокируем строку
  SELECT … FROM readers WHERE id = $2 FOR UPDATE   -- читатель есть и активен?
  SELECT COUNT(*) FROM loans WHERE reader_id = $2 AND NOT is_returned   -- меньше 5?
  -- available_copies > 0?
  UPDATE books SET available_copies = available_copies - 1 …
  INSERT INTO loans (…) RETURNING id
COMMIT          -- или ROLLBACK при любой ошибке на любом шаге
```

- **ROLLBACK.** `Store.WithTx` откатывает транзакцию, если функция вернула ошибку; `defer tx.Rollback()` срабатывает при любом раннем выходе, в том числе при панике. После неудачной выдачи в базе не меняется ничего (сценарий 17).
- **Одновременные выдачи.** `SELECT … FOR UPDATE` блокирует строку книги до конца транзакции. Второй запрос на ту же книгу ждёт, а затем видит уже уменьшенное `available_copies`. Из 10 одновременных запросов на последний экземпляр успешен ровно один (сценарий 18 и тест `TestIntegrationConcurrentLastCopy`). Блокировка строки читателя так же защищает лимит в 5 выдач.
- **Страховка на уровне базы.** `CHECK (available_copies >= 0)` не даст сохранить отрицательное значение, даже если бы проверка в коде была пропущена.

Возврат (`LoanService.Return`) — тоже транзакция: блокировка выдачи (защита от двойного возврата), блокировка книги, `available_copies + 1`, отметка о возврате. Изменение и удаление книг и читателей тоже выполняются в транзакциях с блокировкой строки. Статистика читает данные в транзакции `REPEATABLE READ READ ONLY`, поэтому все цифры относятся к одному моменту времени.

## Формат ответа и HTTP-коды

Формат ответа не изменился с первой части:

```json
{ "statusCode": 200, "isSuccess": true, "result": {}, "errorCode": null, "errorMessage": null }
```

```json
{ "statusCode": 409, "isSuccess": false, "result": null, "errorCode": "BOOK_NOT_AVAILABLE", "errorMessage": "Нет доступных экземпляров книги" }
```

| Код | Когда | Примеры `errorCode` |
|---|---|---|
| 200 / 201 | Успех / создание | — |
| 400 | Некорректные данные | `INVALID_JSON`, `VALIDATION_ERROR`, `INVALID_ID`, `INVALID_QUERY` |
| 401 | Нет токена, токен недействителен или просрочен; неверный пароль | `AUTH_REQUIRED`, `INVALID_TOKEN`, `TOKEN_EXPIRED`, `INVALID_CREDENTIALS` |
| 403 | Токен действителен, но роли недостаточно | `FORBIDDEN` |
| 404 | Ресурс или маршрут не существует | `BOOK_NOT_FOUND`, `READER_NOT_FOUND`, `LOAN_NOT_FOUND`, `ROUTE_NOT_FOUND` |
| 405 | Метод не поддерживается | `METHOD_NOT_ALLOWED` (+ заголовок `Allow`) |
| 409 | Нарушено бизнес-правило | `EMAIL_ALREADY_EXISTS`, `USERNAME_ALREADY_EXISTS`, `BOOK_NOT_AVAILABLE`, `LOAN_LIMIT_EXCEEDED`, … |
| 500 | Непредвиденная ошибка | `INTERNAL_ERROR` |
| 503 | База данных недоступна | `DB_UNAVAILABLE` |

## Endpoints и права доступа

Всего 24 endpoints: 19 из первой части + 5 новых.

| Метод | Endpoint | Описание | Доступ |
|---|---|---|---|
| GET | `/api/health` | Работоспособность приложения | публичный |
| GET | `/api/health/db` | Соединение с PostgreSQL (только статус, без реквизитов) | публичный |
| POST | `/api/auth/register` | Регистрация (роль `USER`) | публичный |
| POST | `/api/auth/login` | Вход, выдача JWT | публичный |
| GET | `/api/auth/me` | Текущий пользователь | USER, ADMIN |
| GET | `/api/books` | Все книги | USER, ADMIN |
| GET | `/api/books/{id}` | Книга по ID | USER, ADMIN |
| GET | `/api/books/search` | Поиск: `title`, `author`, `genre`, `year` | USER, ADMIN |
| POST | `/api/books` | Добавить книгу | ADMIN |
| PUT | `/api/books/{id}` | Обновить книгу | ADMIN |
| DELETE | `/api/books/{id}` | Удалить книгу | ADMIN |
| GET | `/api/readers` | Все читатели; `?name=` — поиск | ADMIN |
| GET | `/api/readers/{id}` | Читатель по ID | ADMIN |
| POST | `/api/readers` | Зарегистрировать читателя | ADMIN |
| PUT | `/api/readers/{id}` | Обновить данные | ADMIN |
| DELETE | `/api/readers/{id}` | Удалить читателя | ADMIN |
| GET | `/api/readers/{id}/loans` | История выдач читателя | ADMIN |
| GET | `/api/loans` | Все выдачи | ADMIN |
| GET | `/api/loans/{id}` | Выдача по ID | ADMIN |
| GET | `/api/loans/active` | Активные выдачи | ADMIN |
| POST | `/api/loans` | Выдать книгу (транзакция) | ADMIN |
| PUT | `/api/loans/{id}/return` | Вернуть книгу (транзакция) | ADMIN |
| GET | `/api/statistics` | Статистика | ADMIN |

### Тела запросов

| Endpoint | Поля | Правила |
|---|---|---|
| `POST /api/auth/register` | `username`, `email`, `password` | username 3–50 символов, корректный email, пароль ≥ 8 символов |
| `POST /api/auth/login` | `email`, `password` | — |
| `POST/PUT /api/books` | `title`, `author`, `year`, `genre`, `totalCopies` | title и author обязательны, year 1…текущий, totalCopies ≥ 1 |
| `POST/PUT /api/readers` | `firstName`, `lastName`, `email`, `age`, `isActive` | всё, кроме `isActive` (по умолчанию `true`); age 6–120 |
| `POST /api/loans` | `bookId`, `readerId` | оба обязательны |

Неизвестные поля в JSON отклоняются с кодом 400; размер тела ограничен 1 МБ.

## Бизнес-правила

Все правила первой части сохранены и теперь проверяются внутри транзакций PostgreSQL.

| Правило | Где | Ответ |
|---|---|---|
| Нельзя выдать несуществующую книгу | `LoanService.Create` | 404 `BOOK_NOT_FOUND` |
| Нельзя выдать книгу несуществующему / неактивному читателю | `LoanService.Create` | 404 `READER_NOT_FOUND` / 409 `READER_INACTIVE` |
| Нельзя выдать книгу при `available_copies = 0` | `takeCopy` | 409 `BOOK_NOT_AVAILABLE` |
| Выдача уменьшает, возврат увеличивает `available_copies` | `takeCopy` / `returnCopy` | — |
| Нельзя повторно вернуть книгу | `LoanService.Return` | 409 `LOAN_ALREADY_RETURNED` |
| Не больше 5 активных выдач у читателя | `LoanService.Create` | 409 `LOAN_LIMIT_EXCEEDED` |
| Нельзя удалить книгу / читателя с активными выдачами | `BookService.Delete` / `ReaderService.Delete` | 409 `BOOK_HAS_ACTIVE_LOANS` / `READER_HAS_ACTIVE_LOANS` |
| Email читателя уникален (без учёта регистра) | `UNIQUE` + `ReaderService` | 409 `EMAIL_ALREADY_EXISTS` |
| Email и username пользователя уникальны | `UNIQUE` + `AuthService` | 409 `EMAIL_ALREADY_EXISTS` / `USERNAME_ALREADY_EXISTS` |
| `totalCopies` нельзя сделать меньше числа выданных | `BookService.Update` | 409 `INVALID_COPIES` |

Если у книги или читателя есть только завершённые выдачи, удаление разрешено; их история удаляется вместе с ними (`ON DELETE CASCADE`).

## Безопасность

| Угроза | Защита |
|---|---|
| SQL-инъекции | Только параметризованные запросы (`$1`, `$2`…), значения никогда не вклеиваются в SQL. Спецсимволы `%` и `_` в поиске экранируются. `{id}` из пути должен быть числом (иначе 400). |
| Утечка паролей | Пароли хранятся только как bcrypt-хеши; `PasswordHash` помечен `json:"-"` и не попадает в ответы. |
| Подбор email при входе | Одинаковый ответ `INVALID_CREDENTIALS` для неизвестного email и неверного пароля; для неизвестного email всё равно выполняется сравнение bcrypt, чтобы время ответа не выдавало результат. |
| Поддельные токены | Проверка подписи HS256; разрешён только алгоритм HS256 (токены с `alg: none` и другими алгоритмами отклоняются); `exp` обязателен. |
| Секреты в репозитории | Секрет JWT и пароль БД — в переменных окружения; `.env` в `.gitignore`; приложение не стартует с секретом короче 32 символов. |
| Раскрытие реквизитов БД | `/api/health/db` возвращает только `up` / 503; внутренние ошибки логируются, клиенту уходит общий `INTERNAL_ERROR`. |
| Большие запросы | Тело ограничено 1 МБ; таймаут чтения заголовков 5 с; таймаут каждого SQL-запроса 5 с. |

## Тесты

21 автоматизированный тест (пакет `testing`).

```bash
go test ./...                                     # без базы: интеграционные тесты пропускаются

# с PostgreSQL (порт — как в .env)
TEST_DATABASE_URL="postgres://library:library@localhost:5432/library?sslmode=disable" go test ./... -v
```

Каждый интеграционный тест создаёт собственную временную схему PostgreSQL, применяет к ней `001_init.sql` и удаляет её после теста — данные основной базы не затрагиваются.

| Группа | Тесты | Что проверяют |
|---|---|---|
| HTTP-обработчики, `httptest` (7) | `router/router_test.go` | `/api/health` публичный; `/api/health/db` → 503 без реквизитов; без токена / неверный / чужая подпись / просроченный → 401; роль USER на изменение → 403; некорректный JSON → 400; база недоступна → 503; неизвестный маршрут → 404, метод → 405 |
| Аутентификация (3) | `auth/token_test.go` | выпуск и разбор JWT; просроченный токен; поддельный, чужой, `alg: none` |
| Интеграция с PostgreSQL (8) | `services/integration_test.go` | CRUD книги и сохранность после переподключения; уникальность email; **ROLLBACK при ошибке выдачи**; **одновременная выдача последнего экземпляра**; лимит 5 выдач, запрет удаления, повторный возврат; защита от SQL-инъекций; статистика; регистрация (bcrypt-хеш), вход, неверный пароль |
| Модульные (3) | `services/validation_test.go` | валидация книги; валидация регистрации; расчёт процента |

## Где используются механизмы Go

| Механизм | Где в проекте |
|---|---|
| Структуры | `models.Book`, `Reader`, `Loan`, `User`; `services.Statistics`; `auth.Claims` |
| Карты | `statusByKind` в `response` (вид ошибки → HTTP-код); карта путей и разрешённых методов для 405 в `router` |
| Срезы | результаты запросов `[]models.Book` и др.; сборка условий поиска `conds []string` и параметров `args []any` в `BookRepository.Search` |
| Массив `[12]int` | `Statistics.LoansByMonth`, заполняется в `StatsRepository.LoansByMonth` |
| Указатели | `*models.Book` в `takeCopy` / `returnCopy`; `Create(ctx, b *Book)` записывает ID из `RETURNING id`; `ReturnedAt *time.Time` ↔ `sql.NullTime`; `IsActive *bool`; `*string` в ответе |
| Интерфейсы | `DBTX` (общее у `*sql.DB` и `*sql.Tx`); `Pinger` в `HealthHandler`; `error` и свой `AppError`, `DuplicateError` |
| Несколько возвращаемых значений и `error` | `GetBook(ctx, id) (*Book, error)`, `Issue(...) (string, time.Time, error)`; `errors.Is` / `errors.As` для `sql.ErrNoRows`, `pgconn.PgError`, `jwt.ErrTokenExpired` |
| `context.Context` | передаётся из запроса до SQL; `context.WithTimeout` на каждый запрос; данные пользователя в контексте (`auth.WithIdentity`); `signal.NotifyContext` для остановки по Ctrl+C |
| Функции как значения и замыкания | `Store.WithTx(ctx, opts, func(tx *Store) error)`; `now func() time.Time` для тестов; middleware `Authenticate(tokens)` и `RequireRole(roles...)` |
| `defer` | `defer tx.Rollback()`, `defer rows.Close()`, `defer cancel()` |
| Горутины и каналы | сервер в отдельной горутине и канал ошибок в `main`; 10 горутин в тесте одновременной выдачи |
| Маршрутизация | `http.ServeMux` с шаблонами `МЕТОД /путь/{id}`; `r.PathValue("id")`; `r.URL.Query()`; разделение на публичные и защищённые маршруты в `router.New` |
| Middleware | `Logging`, `Recover`, `Authenticate`, `RequireRole` |
| `embed` | `migrations.InitSQL` — SQL-скрипт встроен в бинарник через `//go:embed` |

## Результаты 20 сценариев

Сценарии выполнены через `curl` на запущенном сервере с чистой базой (`docker compose down -v && docker compose up -d`), по порядку.

| № | Сценарий | Ожидается | Результат |
|---|---|---|---|
| 1 | Проверка работоспособности сервера | 200 | ✅ 200 |
| 2 | Проверка подключения к PostgreSQL | 200 | ✅ 200 `{"database":"up"}` |
| 3 | Регистрация нового пользователя | 201 | ✅ 201, роль `USER` |
| 4 | Повторная регистрация Email | 409 | ✅ 409 `EMAIL_ALREADY_EXISTS` (email в другом регистре) |
| 5 | Авторизация с корректными данными | 200, JWT | ✅ 200, `token` |
| 6 | Авторизация с неверным паролем | 401 | ✅ 401 `INVALID_CREDENTIALS` |
| 7 | Защищённый API без токена | 401 | ✅ 401 `AUTH_REQUIRED` |
| 8 | Некорректный JWT | 401 | ✅ 401 `INVALID_TOKEN` |
| 9 | Просроченный JWT | 401 | ✅ 401 `TOKEN_EXPIRED` |
| 10 | Список книг с ролью USER | 200 | ✅ 200 |
| 11 | Создание книги с ролью USER | 403 | ✅ 403 `FORBIDDEN` |
| 12 | Создание книги с ролью ADMIN | 201 | ✅ 201 |
| 13 | Получение книги из PostgreSQL | 200 | ✅ 200 |
| 14 | Обновление и удаление книги | 200 | ✅ 200 / 200 |
| 15 | Сохранность данных после перезапуска | данные сохранены | ✅ книга и пользователь на месте после перезапуска сервера |
| 16 | Выдача книги в транзакции | 201 | ✅ 201 |
| 17 | Ошибка выдачи и ROLLBACK | данные не изменились | ✅ 409 и 404; `available_copies` и число записей в `loans` не изменились |
| 18 | Одновременная выдача последнего экземпляра | одна успешная выдача | ✅ 10 параллельных запросов: 1 × 201, 9 × 409, осталось 0 экземпляров |
| 19 | SQL-инъекция через параметры | безопасно обработано | ✅ `' OR '1'='1` и `'; DROP TABLE books; --` → 200 `[]`; `1 OR 1=1` в пути → 400; таблица цела |
| 20 | Статистика из PostgreSQL | 200, корректные расчёты | ✅ 200; 5 книг, 12 экземпляров, 8 доступно (66.67%), 4 активные выдачи |

Полные запросы и ответы (токены сокращены):

<details>
<summary><b>1. Проверка работоспособности сервера</b> — <code>GET /api/health</code> → 200</summary>

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "status": "ok"
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>2. Проверка подключения к PostgreSQL</b> — <code>GET /api/health/db</code> → 200</summary>

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "database": "up"
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>3. Регистрация нового пользователя</b> — <code>POST /api/auth/register</code> → 201</summary>

Запрос:

```json
{
  "username": "alice",
  "email": "alice@example.com",
  "password": "alice-pass-123"
}
```

Ответ:

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 1,
    "username": "alice",
    "email": "alice@example.com",
    "role": "USER",
    "createdAt": "2026-12-04T17:39:02.303777+05:00"
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>4. Повторная регистрация Email</b> — <code>POST /api/auth/register</code> → 409</summary>

Запрос:

```json
{
  "username": "alice2",
  "email": "ALICE@example.com",
  "password": "another-pass-1"
}
```

Ответ:

```json
{
  "statusCode": 409,
  "isSuccess": false,
  "result": null,
  "errorCode": "EMAIL_ALREADY_EXISTS",
  "errorMessage": "Пользователь с таким email уже зарегистрирован"
}
```
</details>

<details>
<summary><b>5. Авторизация с корректными данными</b> — <code>POST /api/auth/login</code> → 200</summary>

Запрос:

```json
{
  "email": "alice@example.com",
  "password": "alice-pass-123"
}
```

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ…",
    "tokenType": "Bearer",
    "expiresAt": "2026-12-05T17:39:02.558927+05:00",
    "user": {
      "id": 1,
      "username": "alice",
      "email": "alice@example.com",
      "role": "USER",
      "createdAt": "2026-12-04T17:39:02.303777+05:00"
    }
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>6. Авторизация с неверным паролем</b> — <code>POST /api/auth/login</code> → 401</summary>

Запрос:

```json
{
  "email": "alice@example.com",
  "password": "wrong-password"
}
```

Ответ:

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_CREDENTIALS",
  "errorMessage": "Неверный email или пароль"
}
```
</details>

<details>
<summary><b>7. Обращение к защищённому API без токена</b> — <code>GET /api/books</code> → 401</summary>

Ответ:

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "AUTH_REQUIRED",
  "errorMessage": "Требуется авторизация"
}
```
</details>

<details>
<summary><b>8. Обращение с некорректным JWT</b> — <code>GET /api/books</code> → 401</summary>

Заголовок: `Authorization: Bearer this.is.not-a-valid-…`

Ответ:

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_TOKEN",
  "errorMessage": "Недействительный токен"
}
```
</details>

> Просроченный токен подписан настоящим секретом, но exp = час назад

<details>
<summary><b>9. Обращение с просроченным JWT</b> — <code>GET /api/books</code> → 401</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "TOKEN_EXPIRED",
  "errorMessage": "Срок действия токена истёк"
}
```
</details>

<details>
<summary><b>10. Получение списка книг с ролью USER</b> — <code>GET /api/books</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [
    {
      "id": 1,
      "title": "Чистый код",
      "author": "Robert Martin",
      "year": 2008,
      "genre": "IT",
      "totalCopies": 3,
      "availableCopies": 2
    },
    {
      "id": 2,
      "title": "The Go Programming Language",
      "author": "Alan Donovan",
      "year": 2015,
      "genre": "IT",
      "totalCopies": 2,
      "availableCopies": 2
    },
    {
      "id": 3,
      "title": "Война и мир",
      "author": "Лев Толстой",
      "year": 1869,
      "genre": "Роман",
      "totalCopies": 1,
      "availableCopies": 0
    }
  ],
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>11. Попытка создания книги с ролью USER</b> — <code>POST /api/books</code> → 403</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Запрос:

```json
{
  "title": "Dune",
  "author": "Frank Herbert",
  "year": 1965,
  "genre": "Sci-Fi",
  "totalCopies": 4
}
```

Ответ:

```json
{
  "statusCode": 403,
  "isSuccess": false,
  "result": null,
  "errorCode": "FORBIDDEN",
  "errorMessage": "Недостаточно прав для этой операции"
}
```
</details>

> Администратор создан: POST /api/auth/register + scripts/make_admin.sql →  3 | admin | admin@example.com | ADMIN

<details>
<summary><b>12. Создание книги с ролью ADMIN</b> — <code>POST /api/books</code> → 201</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Запрос:

```json
{
  "title": "Dune",
  "author": "Frank Herbert",
  "year": 1965,
  "genre": "Sci-Fi",
  "totalCopies": 4
}
```

Ответ:

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 4,
    "title": "Dune",
    "author": "Frank Herbert",
    "year": 1965,
    "genre": "Sci-Fi",
    "totalCopies": 4,
    "availableCopies": 4
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>13. Получение книги из PostgreSQL</b> — <code>GET /api/books/4</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 4,
    "title": "Dune",
    "author": "Frank Herbert",
    "year": 1965,
    "genre": "Sci-Fi",
    "totalCopies": 4,
    "availableCopies": 4
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>14. Обновление книги</b> — <code>PUT /api/books/4</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Запрос:

```json
{
  "title": "Dune",
  "author": "Frank Herbert",
  "year": 1965,
  "genre": "Sci-Fi",
  "totalCopies": 5
}
```

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 4,
    "title": "Dune",
    "author": "Frank Herbert",
    "year": 1965,
    "genre": "Sci-Fi",
    "totalCopies": 5,
    "availableCopies": 5
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>14. Удаление книги</b> — <code>DELETE /api/books/5</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "deletedId": 5
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

> Сервер остановлен и запущен заново

<details>
<summary><b>15. Сохранность данных после перезапуска</b> — <code>GET /api/books/4</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 4,
    "title": "Dune",
    "author": "Frank Herbert",
    "year": 1965,
    "genre": "Sci-Fi",
    "totalCopies": 5,
    "availableCopies": 5
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>15. Пользователь тоже сохранился: вход после перезапуска</b> — <code>POST /api/auth/login</code> → 200</summary>

Запрос:

```json
{
  "email": "alice@example.com",
  "password": "alice-pass-123"
}
```

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ…",
    "tokenType": "Bearer",
    "expiresAt": "2026-12-05T17:39:05.6569568+05:00",
    "user": {
      "id": 1,
      "username": "alice",
      "email": "alice@example.com",
      "role": "USER",
      "createdAt": "2026-12-04T17:39:02.303777+05:00"
    }
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>16. Выдача книги с использованием транзакции</b> — <code>POST /api/loans</code> → 201</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Запрос:

```json
{
  "bookId": 4,
  "readerId": 1
}
```

Ответ:

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 4,
    "bookId": 4,
    "readerId": 1,
    "borrowedAt": "2026-12-04T17:39:05+05:00",
    "dueDate": "2026-12-18T17:39:05+05:00",
    "returnedAt": null,
    "isReturned": false
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>17. До: книга 3 (0 доступных экземпляров)</b> — <code>GET /api/books/3</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 3,
    "title": "Война и мир",
    "author": "Лев Толстой",
    "year": 1869,
    "genre": "Роман",
    "totalCopies": 1,
    "availableCopies": 0
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>17. Ошибка выдачи → ROLLBACK</b> — <code>POST /api/loans</code> → 409</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Запрос:

```json
{
  "bookId": 3,
  "readerId": 1
}
```

Ответ:

```json
{
  "statusCode": 409,
  "isSuccess": false,
  "result": null,
  "errorCode": "BOOK_NOT_AVAILABLE",
  "errorMessage": "Нет доступных экземпляров книги"
}
```
</details>

<details>
<summary><b>17. Ошибка выдачи несуществующему читателю → ROLLBACK</b> — <code>POST /api/loans</code> → 404</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Запрос:

```json
{
  "bookId": 4,
  "readerId": 999
}
```

Ответ:

```json
{
  "statusCode": 404,
  "isSuccess": false,
  "result": null,
  "errorCode": "READER_NOT_FOUND",
  "errorMessage": "Читатель не найден"
}
```
</details>

<details>
<summary><b>17. После: книга 3 не изменилась</b> — <code>GET /api/books/3</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 3,
    "title": "Война и мир",
    "author": "Лев Толстой",
    "year": 1869,
    "genre": "Роман",
    "totalCopies": 1,
    "availableCopies": 0
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

> Записей в loans до ошибочных выдач: 4, после: 4; доступно экземпляров Dune: 4 (было 4 после выдачи в сценарии 16)

> 18 | 10 одновременных POST /api/loans на книгу "Last Copy" (1 экземпляр): ответы: 1 × 201; 9 × 409;  доступно экземпляров после: 0

<details>
<summary><b>19. SQL-инъекция в query-параметре</b> — <code>GET /api/books/search?author=%27%20OR%20%271%27%3D%271</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [],
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>19. SQL-инъекция DROP TABLE</b> — <code>GET /api/books/search?title=%27%3B%20DROP%20TABLE%20books%3B%20--</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [],
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>19. SQL-инъекция в path-параметре</b> — <code>GET /api/books/1%20OR%201=1</code> → 400</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 400,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_ID",
  "errorMessage": "ID должен быть положительным целым числом"
}
```
</details>

> После попыток инъекции таблица books цела: 5 книг

<details>
<summary><b>20. Получение статистики из PostgreSQL</b> — <code>GET /api/statistics</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "totalBooks": 5,
    "totalCopies": 12,
    "availableCopies": 8,
    "availabilityPercent": 66.67,
    "totalReaders": 2,
    "activeLoans": 4,
    "overdueLoans": 0,
    "topBooks": [
      {
        "bookId": 1,
        "title": "Чистый код",
        "author": "Robert Martin",
        "loanCount": 2
      },
      {
        "bookId": 3,
        "title": "Война и мир",
        "author": "Лев Толстой",
        "loanCount": 1
      },
      {
        "bookId": 4,
        "title": "Dune",
        "author": "Frank Herbert",
        "loanCount": 1
      }
    ],
    "year": 2026,
    "loansByMonth": [
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      5
    ]
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>Дополнительно: информация о текущем пользователе</b> — <code>GET /api/auth/me</code> → 200</summary>

Заголовок: `Authorization: Bearer eyJhbGciOiJIUzI1NiIs…`

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 1,
    "username": "alice",
    "email": "alice@example.com",
    "role": "USER",
    "createdAt": "2026-12-04T17:39:02.303777+05:00"
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

