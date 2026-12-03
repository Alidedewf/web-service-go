# Library Management API

REST API для управления библиотекой на Go: книги, читатели, выдача и возврат книг, статистика.

- Только стандартная библиотека Go (`net/http`, `encoding/json`, `sync`), без фреймворков.
- Данные хранятся в оперативной памяти (`map` + `slice`), без базы данных.
- Доступ к общим данным защищён `sync.RWMutex`.

## Содержание

- [Запуск](#запуск)
- [Архитектура](#архитектура)
- [Формат ответа и HTTP-коды](#формат-ответа-и-http-коды)
- [Endpoints](#endpoints)
- [Бизнес-правила](#бизнес-правила)
- [Примеры запросов и ответов](#примеры-запросов-и-ответов)
- [Где используются механизмы Go](#где-используются-механизмы-go)
- [Тесты](#тесты)
- [Результаты 15 сценариев](#результаты-15-сценариев)

## Запуск

Нужен Go 1.22 или новее: шаблоны маршрутов вида `GET /api/books/{id}` появились в этой версии.

```bash
go run ./cmd/server
```

Сервер запускается на `http://localhost:8080`. Проверки проекта:

```bash
go build ./...
go vet ./...
go test ./...
```

### Демо-данные

При запуске в хранилище добавляются данные, чтобы API было удобно сразу пробовать:

| Сущность | Данные |
|---|---|
| Книги | 1 «Чистый код» (3 экз.), 2 «The Go Programming Language» (2 экз.), 3 «Война и мир» (1 экз.) |
| Читатели | 1 Иван Петров, 2 Айгерим Сапарова |
| Выдачи | 1 — книга 1 у читателя 1; 2 — книга 1 у читателя 2 (уже возвращена); 3 — книга 3 у читателя 2 |

Книга 3 выдана целиком (0 доступных экземпляров), а выдача 2 уже возвращена — на них удобно проверять ответы 409.

### Как отправлять запросы

Примеры ниже написаны для `curl` в bash (на Windows — Git Bash). В Windows PowerShell команда `curl` — это псевдоним `Invoke-WebRequest`, поэтому там нужно писать `curl.exe` или пользоваться Postman.

```bash
curl -X POST localhost:8080/api/books \
  -H "Content-Type: application/json" \
  -d '{"title":"Dune","author":"Frank Herbert","year":1965,"genre":"Sci-Fi","totalCopies":4}'
```

## Архитектура

```
library-management-api/
├── cmd/server/
│   ├── main.go              — сборка приложения и запуск сервера на :8080
│   └── seed.go              — демо-данные
└── internal/
    ├── models/              — структуры Book, Reader, Loan
    ├── storage/memory.go    — хранилище в памяти: map + sync.RWMutex
    ├── services/            — бизнес-логика, валидация, статистика
    ├── handlers/            — HTTP-обработчики: разбор запроса → сервис → ответ
    ├── response/            — единый формат JSON-ответа
    ├── apperror/            — типизированные ошибки бизнес-логики
    ├── middleware/          — логирование запросов и перехват panic
    └── router/router.go     — маршруты (http.ServeMux), обработка 404 и 405
```

Запрос проходит слои сверху вниз, и каждый слой знает только о нижележащем:

```
HTTP-запрос
   ↓
middleware (Logging → Recover)
   ↓
router (http.ServeMux)        — выбирает обработчик по методу и пути
   ↓
handlers                      — читает path/query-параметры и JSON, вызывает сервис
   ↓
services                      — проверяет данные и бизнес-правила, берёт мьютекс
   ↓
storage                       — map[int]Book, map[int]Reader, map[int]Loan
```

Основные решения:

- **Сервисы не знают про HTTP.** Они возвращают `*apperror.AppError` с видом ошибки (валидация / не найдено / конфликт), а пакет `response` превращает его в HTTP-код 400 / 404 / 409. Любая другая ошибка становится 500.
- **Блокировку берёт сервис, а не хранилище.** Мьютекс удерживается на всю бизнес-операцию, например «проверить, что экземпляр есть, → уменьшить счётчик → создать выдачу». Иначе два одновременных запроса могли бы забрать один последний экземпляр.
- **Зависимости передаются снаружи.** `main` создаёт хранилище и передаёт его сервисам, сервисы — обработчикам. Поэтому в тестах приложение собирается так же, но с пустым хранилищем.

## Формат ответа и HTTP-коды

Все ответы имеют одинаковую структуру.

Успех:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {},
  "errorCode": null,
  "errorMessage": null
}
```

Ошибка:

```json
{
  "statusCode": 409,
  "isSuccess": false,
  "result": null,
  "errorCode": "BOOK_NOT_AVAILABLE",
  "errorMessage": "Нет доступных экземпляров книги"
}
```

| Код | Когда | Примеры `errorCode` |
|---|---|---|
| 200 OK | Успешное получение или изменение | — |
| 201 Created | Успешное создание | — |
| 400 Bad Request | Некорректные данные | `INVALID_JSON`, `VALIDATION_ERROR`, `INVALID_ID`, `INVALID_QUERY` |
| 404 Not Found | Ресурс или маршрут не существует | `BOOK_NOT_FOUND`, `READER_NOT_FOUND`, `LOAN_NOT_FOUND`, `ROUTE_NOT_FOUND` |
| 405 Method Not Allowed | Метод не поддерживается для этого пути | `METHOD_NOT_ALLOWED` (+ заголовок `Allow`) |
| 409 Conflict | Нарушено бизнес-правило | `EMAIL_ALREADY_EXISTS`, `BOOK_NOT_AVAILABLE`, `LOAN_ALREADY_RETURNED`, … |
| 500 Internal Server Error | Непредвиденная ошибка или panic | `INTERNAL_ERROR` |

## Endpoints

Всего 19 endpoints.

### Books

| Метод | Endpoint | Описание | Успех |
|---|---|---|---|
| GET | `/api/books` | Все книги | 200 |
| GET | `/api/books/{id}` | Книга по ID | 200 |
| POST | `/api/books` | Добавить книгу | 201 |
| PUT | `/api/books/{id}` | Обновить книгу | 200 |
| DELETE | `/api/books/{id}` | Удалить книгу | 200 |
| GET | `/api/books/search` | Фильтрация: `title`, `author` (подстрока, без учёта регистра), `genre`, `year` (точное совпадение) | 200 |

### Readers

| Метод | Endpoint | Описание | Успех |
|---|---|---|---|
| GET | `/api/readers` | Все читатели; `?name=` — поиск по имени и фамилии | 200 |
| GET | `/api/readers/{id}` | Читатель по ID | 200 |
| POST | `/api/readers` | Зарегистрировать читателя | 201 |
| PUT | `/api/readers/{id}` | Обновить данные | 200 |
| DELETE | `/api/readers/{id}` | Удалить читателя | 200 |
| GET | `/api/readers/{id}/loans` | История выдач читателя | 200 |

### Loans и Statistics

| Метод | Endpoint | Описание | Успех |
|---|---|---|---|
| GET | `/api/loans` | Все выдачи | 200 |
| GET | `/api/loans/{id}` | Выдача по ID | 200 |
| POST | `/api/loans` | Выдать книгу | 201 |
| PUT | `/api/loans/{id}/return` | Вернуть книгу | 200 |
| GET | `/api/loans/active` | Активные выдачи | 200 |
| GET | `/api/statistics` | Статистика библиотеки | 200 |

### Тела запросов

| Endpoint | Поля | Обязательные |
|---|---|---|
| `POST/PUT /api/books` | `title`, `author`, `year`, `genre`, `totalCopies` | `title`, `author`, `year` (1…текущий год), `totalCopies` ≥ 1 |
| `POST/PUT /api/readers` | `firstName`, `lastName`, `email`, `age`, `isActive` | все, кроме `isActive` (по умолчанию `true`); `age` от 6 до 120 |
| `POST /api/loans` | `bookId`, `readerId` | оба |

`id` и `availableCopies` назначает сервер. Неизвестные поля в JSON отклоняются с кодом 400.

## Бизнес-правила

| Правило | Где проверяется | Ответ |
|---|---|---|
| Нельзя выдать несуществующую книгу | `LoanService.Create` | 404 `BOOK_NOT_FOUND` |
| Нельзя выдать книгу несуществующему читателю | `LoanService.Create` | 404 `READER_NOT_FOUND` |
| Нельзя выдать книгу неактивному читателю | `LoanService.Create` | 409 `READER_INACTIVE` |
| Нельзя выдать книгу, если `AvailableCopies == 0` | `takeCopy` | 409 `BOOK_NOT_AVAILABLE` |
| При выдаче `AvailableCopies` уменьшается на 1 | `takeCopy` | — |
| При возврате `AvailableCopies` увеличивается на 1 | `returnCopy` | — |
| Нельзя повторно вернуть книгу | `LoanService.Return` | 409 `LOAN_ALREADY_RETURNED` |
| Не больше 5 активных выдач у читателя (`MaxActiveLoansPerReader`) | `LoanService.Create` | 409 `LOAN_LIMIT_EXCEEDED` |
| Нельзя удалить книгу с активными выдачами | `BookService.Delete` | 409 `BOOK_HAS_ACTIVE_LOANS` |
| Нельзя удалить читателя с активными выдачами | `ReaderService.Delete` | 409 `READER_HAS_ACTIVE_LOANS` |
| Email читателя уникален (без учёта регистра) | `ReaderService.Create/Update` | 409 `EMAIL_ALREADY_EXISTS` |
| `TotalCopies` нельзя сделать меньше числа выданных | `BookService.Update` | 409 `INVALID_COPIES` |

Срок возврата — 14 дней с момента выдачи (`LoanPeriodDays`). Выдача считается просроченной, если она не возвращена, а `DueDate` уже прошёл.

## Примеры запросов и ответов

### Выдать книгу

```bash
curl -X POST localhost:8080/api/loans \
  -H "Content-Type: application/json" \
  -d '{"bookId":2,"readerId":1}'
```

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 4,
    "bookId": 2,
    "readerId": 1,
    "borrowedAt": "2026-12-03T17:13:10+05:00",
    "dueDate": "2026-12-17T17:13:10+05:00",
    "returnedAt": null,
    "isReturned": false
  },
  "errorCode": null,
  "errorMessage": null
}
```

### Поиск книг

```bash
curl "localhost:8080/api/books/search?author=martin&genre=it"
```

### Неподдерживаемый метод

```bash
curl -X PATCH localhost:8080/api/books/1
```

```json
{
  "statusCode": 405,
  "isSuccess": false,
  "result": null,
  "errorCode": "METHOD_NOT_ALLOWED",
  "errorMessage": "Метод PATCH не поддерживается. Разрешено: GET, PUT, DELETE"
}
```

### Статистика

`GET /api/statistics` возвращает:

| Поле | Значение |
|---|---|
| `totalBooks` | количество наименований книг |
| `totalCopies` / `availableCopies` | всего экземпляров / доступных экземпляров |
| `availabilityPercent` | доля доступных экземпляров, % (`float64`) |
| `totalReaders` | зарегистрированные читатели |
| `activeLoans` / `overdueLoans` | активные / просроченные выдачи |
| `topBooks` | топ-3 самых выдаваемых книг |
| `year`, `loansByMonth` | выдачи за текущий год по месяцам: массив из 12 чисел, индекс 0 — январь |

Всё вычисляется из текущих данных при каждом запросе.

Другие примеры запросов и ответов — в разделе [Результаты 15 сценариев](#результаты-15-сценариев).

## Где используются механизмы Go

| Механизм | Где в проекте |
|---|---|
| `struct` | Модели `Book`, `Reader`, `Loan` (`internal/models`); `Statistics`, `BookFilter`, `ReaderInput`, `LoanInput` (`internal/services`) |
| `map[int]Book`, `map[int]Reader`, `map[int]Loan` | Хранение данных по ID в `storage.Memory` |
| `map[int]int` | Подсчёт выдач каждой книги для топ-3 (`StatisticsService.Get`) |
| Срезы `[]Book` и др. | Списки и результаты фильтрации: `AllBooks`, `Search`, `GetActive`, `Loans`; срез `result[:3]` в `topBooks` |
| Массив `[12]int` | `Statistics.LoansByMonth` — выдачи по месяцам |
| `int`, `string`, `bool`, `float64` | Поля моделей; `float64` — `availabilityPercent` в функции `percent` |
| `const` | `MaxActiveLoansPerReader`, `LoanPeriodDays`, `MinBookYear`, `MinReaderAge`, `MaxReaderAge` (`services/constants.go`); `iota` для видов ошибок в `apperror` |
| `if`, `else`, `switch`, `for` | Валидация (`validateBook`, `switch` в `validateReaderInput`), выбор HTTP-кода в `response.FromError`, циклы поиска и подсчёта во всех сервисах |
| Указатели | `*models.Book` в `takeCopy`/`returnCopy`, `Update`, `normalizeBook`; `AddBook(b *Book)` записывает ID в объект вызывающего кода; `ReturnedAt *time.Time` (`nil` — не возвращена); `IsActive *bool` в `ReaderInput` (`nil` — поле не передано); `*string` в `APIResponse` (`null` в JSON) |
| Несколько возвращаемых значений | `GetBook(id) (*Book, error)`, `GetByID`, `Update`, `Create`, `Return`, `parseID(r) (int, error)` |
| `error` | Свой тип `apperror.AppError` с методом `Error()`; `errors.As` в `response.FromError`; `storage.ErrNotFound` |
| Функции как значения | Поле `now func() time.Time` в `LoanService`/`StatisticsService` (подменяется в тестах); замыкание `methodNotAllowed(allowed)` в роутере |
| Методы и встраивание | `sync.RWMutex` встроен в `storage.Memory`; `http.ResponseWriter` встроен в `statusRecorder` |
| `sync.RWMutex` | `RLock` для чтения, `Lock` для изменения — в каждом методе сервисов |
| `defer` / `recover` | `defer Unlock()` в сервисах; `recover()` в `middleware.Recover` |
| Маршрутизация | `http.ServeMux` с шаблонами `МЕТОД /путь/{id}` (`internal/router`); path-параметры через `r.PathValue("id")`; query-параметры через `r.URL.Query()` в `Search` и `GetAll` читателей; шаблоны без метода отвечают 405, шаблон `/` отвечает 404 |
| Middleware | `Logging` (метод, путь, код, время) и `Recover` (panic → 500), обёртка `Logging(Recover(mux))` |
| JSON | `encoding/json`: `json.NewDecoder` с `DisallowUnknownFields` и ограничением размера тела (`decodeJSON`), `json.NewEncoder` в `response` |

### Собственные функции (кроме HTTP-обработчиков)

| Пакет | Функции |
|---|---|
| `storage` | `NewMemory`, `AllBooks`, `GetBook`, `AddBook`, `SaveBook`, `DeleteBook`, а также аналоги для читателей и выдач |
| `services` | `validateBook`, `normalizeBook`, `matchesFilter`, `containsFold`, `bookHasActiveLoans`, `validateReaderInput`, `normalizeReaderInput`, `isValidEmail`, `emailTaken`, `matchesName`, `countActiveLoans`, `takeCopy`, `returnCopy`, `isOverdue`, `topBooks`, `percent` |
| `handlers` | `parseID`, `decodeJSON` |
| `response` | `Success`, `Error`, `FromError` |
| `apperror` | `Validation`, `NotFound`, `Conflict` |

## Тесты

16 тестов на пакете `testing`, из них 5 — тесты HTTP-обработчиков через `net/http/httptest`.

```bash
go test ./... -v
```

| Файл | Что проверяет |
|---|---|
| `services/book_service_test.go` | создание книги и `AvailableCopies`; валидация (табличный тест); поиск по автору и жанру |
| `services/reader_service_test.go` | уникальность email без учёта регистра; `isActive` по умолчанию |
| `services/loan_service_test.go` | уменьшение экземпляров и 409 при нуле; несуществующий и неактивный читатель; лимит 5 выдач; возврат и запрет повторного; запрет удаления при активной выдаче; статистика (просрочка, топ-3, месяцы, процент) |
| `router/router_test.go` (httptest) | создание и получение книги; некорректный JSON → 400; дубликат email → 409; сценарий выдачи и возврата; неизвестный маршрут → 404 и неподдерживаемый метод → 405 |

## Результаты 15 сценариев

Сценарии выполнены через `curl` на запущенном сервере с демо-данными, по порядку. Сценарий 15 проверен в двух вариантах: битый JSON и отсутствие обязательного поля.

| № | Сценарий | Запрос | Ожидается | Получено | |
|---|---|---|---|---|---|
| 1 | Получение списка книг | `GET /api/books` | 200 | 200 | ✅ |
| 2 | Создание книги | `POST /api/books` | 201 | 201 | ✅ |
| 3 | Получение книги по ID | `GET /api/books/1` | 200 | 200 | ✅ |
| 4 | Обновление книги | `PUT /api/books/4` | 200 | 200 | ✅ |
| 5 | Поиск книг по автору | `GET /api/books/search?author=Martin&genre=IT` | 200 | 200 | ✅ |
| 6 | Создание читателя | `POST /api/readers` | 201 | 201 | ✅ |
| 7 | Повторная регистрация Email | `POST /api/readers` | 409 | 409 | ✅ |
| 8 | Выдача доступной книги | `POST /api/loans` | 201 | 201 | ✅ |
| 9 | Выдача книги без доступных экземпляров | `POST /api/loans` | 409 | 409 | ✅ |
| 10 | Выдача книги несуществующему читателю | `POST /api/loans` | 404 | 404 | ✅ |
| 11 | Возврат книги | `PUT /api/loans/4/return` | 200 | 200 | ✅ |
| 12 | Повторный возврат | `PUT /api/loans/4/return` | 409 | 409 | ✅ |
| 13 | Получение истории выдач читателя | `GET /api/readers/1/loans` | 200 | 200 | ✅ |
| 14 | Получение статистики | `GET /api/statistics` | 200 | 200 | ✅ |
| 15 | Некорректный JSON | `POST /api/books` | 400 | 400 | ✅ |
| 15 | Отсутствует обязательное поле | `POST /api/books` | 400 | 400 | ✅ |

Полные запросы и ответы (раскройте нужный сценарий):

<details>
<summary><b>1. Получение списка книг</b> — <code>GET /api/books</code> → 200</summary>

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
<summary><b>2. Создание книги</b> — <code>POST /api/books</code> → 201</summary>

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
<summary><b>3. Получение книги по ID</b> — <code>GET /api/books/1</code> → 200</summary>

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 1,
    "title": "Чистый код",
    "author": "Robert Martin",
    "year": 2008,
    "genre": "IT",
    "totalCopies": 3,
    "availableCopies": 2
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>4. Обновление книги</b> — <code>PUT /api/books/4</code> → 200</summary>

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
<summary><b>5. Поиск книг по автору</b> — <code>GET /api/books/search?author=Martin&genre=IT</code> → 200</summary>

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
    }
  ],
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>6. Создание читателя</b> — <code>POST /api/readers</code> → 201</summary>

Запрос:

```json
{
  "firstName": "Dana",
  "lastName": "Lee",
  "email": "dana@example.com",
  "age": 19
}
```

Ответ:

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 3,
    "firstName": "Dana",
    "lastName": "Lee",
    "email": "dana@example.com",
    "age": 19,
    "isActive": true
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>7. Повторная регистрация Email</b> — <code>POST /api/readers</code> → 409</summary>

Запрос:

```json
{
  "firstName": "Other",
  "lastName": "Person",
  "email": "dana@example.com",
  "age": 25
}
```

Ответ:

```json
{
  "statusCode": 409,
  "isSuccess": false,
  "result": null,
  "errorCode": "EMAIL_ALREADY_EXISTS",
  "errorMessage": "Читатель с таким email уже зарегистрирован"
}
```
</details>

<details>
<summary><b>8. Выдача доступной книги</b> — <code>POST /api/loans</code> → 201</summary>

Запрос:

```json
{
  "bookId": 2,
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
    "bookId": 2,
    "readerId": 1,
    "borrowedAt": "2026-12-03T17:13:10+05:00",
    "dueDate": "2026-12-17T17:13:10+05:00",
    "returnedAt": null,
    "isReturned": false
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>9. Выдача книги без доступных экземпляров</b> — <code>POST /api/loans</code> → 409</summary>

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
<summary><b>10. Выдача книги несуществующему читателю</b> — <code>POST /api/loans</code> → 404</summary>

Запрос:

```json
{
  "bookId": 2,
  "readerId": 99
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
<summary><b>11. Возврат книги</b> — <code>PUT /api/loans/4/return</code> → 200</summary>

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 4,
    "bookId": 2,
    "readerId": 1,
    "borrowedAt": "2026-12-03T17:13:10+05:00",
    "dueDate": "2026-12-17T17:13:10+05:00",
    "returnedAt": "2026-12-03T17:13:10+05:00",
    "isReturned": true
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>12. Повторный возврат</b> — <code>PUT /api/loans/4/return</code> → 409</summary>

Ответ:

```json
{
  "statusCode": 409,
  "isSuccess": false,
  "result": null,
  "errorCode": "LOAN_ALREADY_RETURNED",
  "errorMessage": "Книга по этой выдаче уже возвращена"
}
```
</details>

<details>
<summary><b>13. Получение истории выдач читателя</b> — <code>GET /api/readers/1/loans</code> → 200</summary>

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [
    {
      "id": 1,
      "bookId": 1,
      "readerId": 1,
      "borrowedAt": "2026-12-03T17:13:09+05:00",
      "dueDate": "2026-12-17T17:13:09+05:00",
      "returnedAt": null,
      "isReturned": false
    },
    {
      "id": 4,
      "bookId": 2,
      "readerId": 1,
      "borrowedAt": "2026-12-03T17:13:10+05:00",
      "dueDate": "2026-12-17T17:13:10+05:00",
      "returnedAt": "2026-12-03T17:13:10+05:00",
      "isReturned": true
    }
  ],
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>14. Получение статистики</b> — <code>GET /api/statistics</code> → 200</summary>

Ответ:

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "totalBooks": 4,
    "totalCopies": 11,
    "availableCopies": 9,
    "availabilityPercent": 81.82,
    "totalReaders": 3,
    "activeLoans": 2,
    "overdueLoans": 0,
    "topBooks": [
      {
        "bookId": 1,
        "title": "Чистый код",
        "author": "Robert Martin",
        "loanCount": 2
      },
      {
        "bookId": 2,
        "title": "The Go Programming Language",
        "author": "Alan Donovan",
        "loanCount": 1
      },
      {
        "bookId": 3,
        "title": "Война и мир",
        "author": "Лев Толстой",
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
      4
    ]
  },
  "errorCode": null,
  "errorMessage": null
}
```
</details>

<details>
<summary><b>15. Некорректный JSON</b> — <code>POST /api/books</code> → 400</summary>

Запрос:

```json
{"title": "Go",
```

Ответ:

```json
{
  "statusCode": 400,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_JSON",
  "errorMessage": "Некорректный JSON: unexpected EOF"
}
```
</details>

<details>
<summary><b>15. Отсутствует обязательное поле</b> — <code>POST /api/books</code> → 400</summary>

Запрос:

```json
{
  "author": "Someone",
  "year": 2020,
  "totalCopies": 1
}
```

Ответ:

```json
{
  "statusCode": 400,
  "isSuccess": false,
  "result": null,
  "errorCode": "VALIDATION_ERROR",
  "errorMessage": "Поле title обязательно"
}
```
</details>

