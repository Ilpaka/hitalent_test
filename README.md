# Departments API | Hitalent

Тестовое задание Хайталент. Дерево подразделений + сотрудники, REST API.

Stack: Go 1.26, net/http, GORM, Postgres 16, goose, Docker.

## Запуск

```bash
docker compose up -d --build
```

Поднимется postgres, потом отдельный контейнер `migrate` накатит миграции, потом стартует app. Порт 8080.

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

Снести данные вместе с volume: 

`docker compose down -v`.

## Локально без docker

```bash
docker compose up -d postgres
make migrate-up
make run
```

В Makefile есть `run`, `build`, `test`, `fmt`, `migrate-up/down/status`, `new-migration NAME=foo`. `make help` - список.

## Эндпоинты

- `POST   /departments/` - создать
- `GET    /departments/{id}` - дерево до depth уровней + сотрудники
- `PATCH  /departments/{id}` - переименовать и/или перенести
- `DELETE /departments/{id}` - удалить (cascade или reassign)
- `POST   /departments/{id}/employees/` - добавить сотрудника
- `GET    /healthz`

### Примеры

Создать корневое и дочернее подразделения:

```bash
curl -X POST localhost:8080/departments/ \
  -H 'Content-Type: application/json' \
  -d '{"name":"Company"}'

curl -X POST localhost:8080/departments/ \
  -H 'Content-Type: application/json' \
  -d '{"name":"Engineering","parent_id":1}'
```

Дерево с сотрудниками:

```bash
curl 'localhost:8080/departments/1?depth=3&include_employees=true&employee_sort=full_name'
```

Query: `depth` (1..5, дефолт 1, всё что больше клампится), `include_employees` (bool, дефолт true), `employee_sort` (`created_at` или `full_name`).

PATCH различает три состояния `parent_id`:

```
{"parent_id": 5}      → поставить значение
{"parent_id": null}   → обнулить (сделать root)
{}                    → не трогать
```

DELETE два режима:

```bash
# снести с поддеревом и сотрудниками
curl -X DELETE 'localhost:8080/departments/1?mode=cascade'

# перевести сотрудников в другое и удалить
curl -X DELETE 'localhost:8080/departments/1?mode=reassign&reassign_to_department_id=2'
```

Сотрудник (`hired_at` опционален, формат `YYYY-MM-DD`):

```bash
curl -X POST localhost:8080/departments/2/employees/ \
  -H 'Content-Type: application/json' \
  -d '{"full_name":"Alice","position":"Engineer","hired_at":"2024-01-15"}'
```

Формат ошибок:

```json
{"error": {"code": "conflict", "message": "..."}}
```

Коды: `not_found` (404), `conflict` / `cycle_detected` (409), `invalid_input` / `bad_request` (400).

## Структура

```
cmd/api          - HTTP-сервер
cmd/migrate      - отдельный бинарь под goose-миграции (запускается в compose до app)
internal/
  config         - env-конфиг
  repository     - модели + GORM + recursive CTE
  service        - бизнес-логика, транзакции
  transport/httpx - handlers, DTO, middleware
migrations       - sql + embed.FS
```

Модели и GORM-теги держу в `repository`, отдельного `domain`-пакета нет - для CRUD-задач по моему мнению - только лишний слой.

## Конфиг

env-переменные:

- `DB_DSN` (обязателен)
- `HTTP_ADDR` (обязателен, например `:8080`)
- `LOG_LEVEL` (debug/info/warn/error, дефолт info)
- `SHUTDOWN_TIMEOUT` (дефолт 10s)

Локально читается из `.env`. В docker-compose значения проставлены в `environment:` (DSN указывает на сервис `postgres`, не на localhost).

## Тесты

```bash
go test -race -count=1 ./...
```

Юнит-тесты в основном на service (валидация, cycle detection, reassign, сборка дерева) и DTO/JSON. Repository юнит-тестами не покрыт - мокать GORM мало смысла, проверял на живой БД во время разработки + через Postman ниже (Всё равно постарался покрыть как можно больше).

## Postman

В корне `postman_collection.json` - 36 запросов на все ручки, включая негативные сценарии (валидации, циклы, reassign с детьми и т.д.).

```bash
npx -y newman run postman_collection.json
```

Если приложение на другом порту:

```bash
npx newman run postman_collection.json --env-var baseUrl=http://localhost:8090
```

Каждый прогон использует timestamp в названиях (чтоб не упереться в уникальные индексы) и в конце удаляет всё созданное.

## Заметки

Несколько неочевидных моментов которые могут вызвать вопросы (Постарался покрыть все дыры, которые могли возникнуть в процессе работы API, думаю позже ещё раз перепроверю код на свежую голову, мб что-то ещё найду).

Уникальность имени в пределах parent - два partial unique индекса. Обычный `UNIQUE(parent_id, name)` в Postgres не запрещает два root-подразделения с одинаковым именем, потому что NULL не равен NULL. Поэтому отдельно индекс на `(parent_id, name) WHERE parent_id IS NOT NULL` и отдельно на `(name) WHERE parent_id IS NULL`.

При PATCH с новым parent - транзакция, SELECT FOR UPDATE на оба узла (по возрастанию id чтоб не словить deadlock), потом recursive CTE проверяет что new_parent не лежит в поддереве. Если лочить только перемещаемый - можно поймать race когда два параллельных PATCH двигают навстречу.

В режиме reassign про детей удаляемого в ТЗ не сказано. С `ON DELETE CASCADE` они бы тихо удалились вместе с сотрудниками, что вряд ли ожидаемо. Если у удаляемого есть дочерние - даю 409, пусть пользователь сам решит: cascade или сначала вынести детей.

hired_at - формат `YYYY-MM-DD` без времени (это DATE в схеме). Сделал свой `Date`-тип в DTO, иначе time.Time мариновался бы в RFC3339.

PATCH `{"parent_id": null}` и `{}` через `*int64` неотличимы - оба превратятся в nil. Завернул в небольшую generic-обёртку с явным `Set bool`, чтобы service понимал что от него хотят.

В CHECK constraints длину считаю через `char_length`, не `length`. Иначе кириллическое имя из 150 символов (300 байт UTF-8) валится на лимите 200.

---

Панов Илья Сергеевич | [ilyapanov07@mail.ru](mailto:ilyapanov07@mail.ru) | @Pilya_07 | developed by Ilpaka 24.05.2026