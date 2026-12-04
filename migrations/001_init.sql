-- Структура базы данных Library Management API.
-- Скрипт идемпотентен: его можно выполнять повторно.

CREATE TABLE IF NOT EXISTS books (
    id               SERIAL PRIMARY KEY,
    title            VARCHAR(255) NOT NULL CHECK (length(trim(title)) > 0),
    author           VARCHAR(255) NOT NULL CHECK (length(trim(author)) > 0),
    year             INTEGER      NOT NULL CHECK (year >= 1),
    genre            VARCHAR(100) NOT NULL DEFAULT '',
    total_copies     INTEGER      NOT NULL CHECK (total_copies >= 1),
    available_copies INTEGER      NOT NULL CHECK (available_copies >= 0),
    CONSTRAINT books_available_le_total CHECK (available_copies <= total_copies)
);

CREATE TABLE IF NOT EXISTS readers (
    id         SERIAL PRIMARY KEY,
    first_name VARCHAR(100) NOT NULL CHECK (length(trim(first_name)) > 0),
    last_name  VARCHAR(100) NOT NULL CHECK (length(trim(last_name)) > 0),
    email      VARCHAR(255) NOT NULL UNIQUE,
    age        INTEGER      NOT NULL CHECK (age BETWEEN 6 AND 120),
    is_active  BOOLEAN      NOT NULL DEFAULT TRUE
);

-- При удалении книги или читателя удаляется и история их выдач.
-- Удаление при активных выдачах запрещает сервис (409).
CREATE TABLE IF NOT EXISTS loans (
    id          SERIAL PRIMARY KEY,
    book_id     INTEGER     NOT NULL REFERENCES books (id) ON DELETE CASCADE,
    reader_id   INTEGER     NOT NULL REFERENCES readers (id) ON DELETE CASCADE,
    borrowed_at TIMESTAMPTZ NOT NULL,
    due_date    TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    is_returned BOOLEAN     NOT NULL DEFAULT FALSE,
    CONSTRAINT loans_due_after_borrow CHECK (due_date > borrowed_at),
    CONSTRAINT loans_returned_consistent CHECK (is_returned = (returned_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS loans_book_id_idx ON loans (book_id);
CREATE INDEX IF NOT EXISTS loans_reader_id_idx ON loans (reader_id);
CREATE INDEX IF NOT EXISTS loans_active_idx ON loans (reader_id) WHERE NOT is_returned;

CREATE TABLE IF NOT EXISTS users (
    id            SERIAL PRIMARY KEY,
    username      VARCHAR(50)  NOT NULL UNIQUE CHECK (length(username) >= 3),
    email         VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(10)  NOT NULL DEFAULT 'USER' CHECK (role IN ('USER', 'ADMIN')),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);
