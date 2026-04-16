# Task Service

Сервис для управления задачами с HTTP API на Go.

## Требования

- Go `1.23+`
- Docker и Docker Compose

## Быстрый запуск через Docker Compose

```bash
docker compose up --build
```

После запуска сервис будет доступен по адресу `http://localhost:8080`.

Если `postgres` уже запускался ранее со старой схемой, пересоздай volume:

```bash
docker compose down -v
docker compose up --build
```

Причина в том, что SQL-файл из `migrations/0001_create_tasks.up.sql` монтируется в `docker-entrypoint-initdb.d` и применяется только при инициализации пустого data volume.

## Swagger

Swagger UI:

```text
http://localhost:8080/swagger/
```

OpenAPI JSON:

```text
http://localhost:8080/swagger/openapi.json
```

## API

Базовый префикс API:

```text
/api/v1
```

Основные маршруты:

- `POST /api/v1/tasks`
- `GET /api/v1/tasks`
- `GET /api/v1/tasks/{id}`
- `PUT /api/v1/tasks/{id}`
- `DELETE /api/v1/tasks/{id}`

## Периодичность задач (recurrence)

В `POST/PUT /api/v1/tasks` можно передать:
- `scheduled_at` (date-time; используется только дата, время игнорируется, храним в UTC на 00:00)
- `recurrence` (опционально)

Типы `recurrence.type`:
- `daily`: `{"type":"daily","every_n_days":N}` (N в диапазоне 1..400)
- `monthly_days`: `{"type":"monthly_days","days_of_month":[1..30]}` (по каждому указанному числу месяца; месяцы без такой даты пропускаются)
- `monthly_parity`: `{"type":"monthly_parity","parity":"even"|"odd"}` (четные/нечетные дни месяца)
- `on_dates`: `{"type":"on_dates","dates":["YYYY-MM-DD", ...]}` (задача существует только на указанных датах)

Поведение при `PUT ...` с `status=done`:
- если `recurrence` не задан (или равен `null`) — задача будет удалена из таблицы
- если `recurrence` задан — задача будет перенесена на следующую дату, а `status` станет `new`
- если следующих дат больше нет (например, `on_dates` закончился) — задача будет удалена

- `scheduled_at` считается опорной датой задачи. Если поле не передано, используется текущая дата в UTC.
- В логике периодичности используется только дата. Время из `scheduled_at` не участвует в вычислении следующего повторения.
- Если при создании или обновлении передана дата в прошлом:
  - без `recurrence` задача переносится на текущую дату
  - с `recurrence` задача переносится на ближайшую следующую допустимую дату
- Повторяющаяся задача не создает отдельные "экземпляры" записей заранее. В таблице хранится одна задача, а при переводе в `done` она либо переносится на следующую дату, либо удаляется.
