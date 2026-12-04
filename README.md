# Hackathon app

Стартовый веб-проект для просмотра и добавления записей. Репозиторий разделён на frontend, backend и nginx gateway. PostgreSQL хранит данные. Backend подключается к Redis и проверяет его доступность при запуске; текущие API-обработчики Redis пока не используют.

## Архитектура

```text
Браузер ──> nginx :8081
              ├── /api/* ──> backend :8080
              │                ├──> PostgreSQL :5432
              │                └──> Redis :6379 (проверка доступности)
              └── /* ──────> frontend :80 (собранная SPA)
```

- **Frontend** — React 19, TypeScript, Vite, Tailwind CSS. Исходники находятся в `frontend/src`. В production Docker-образе Vite собирает статику в builder-стадии; runtime nginx раздаёт только готовый `dist`.
- **Backend** — Go и Gin. Точка входа — `backend/main.go`; конфигурация, подключение к БД, маршруты и начальные данные находятся в отдельных пакетах `config`, `database`, `routers` и `seed`.
- **Nginx gateway** — `nginx/default.conf`. Это единственная публичная точка входа приложения: `/api/` проксируется к Go API, остальные URL — к SPA.
- **PostgreSQL** — основная база данных. При старте backend создаёт таблицы и запускает заполнение начальными данными.
- **Redis** — backend проверяет соединение при старте.
- **Migrations** — SQL-файлы в `migrations/`, запускаются отдельным одноразовым `golang-migrate` runner. Пока реальная схема не определена, миграций нет и runner не включён в обычный запуск.

## Требования

- Docker Engine и Docker Compose plugin — для полного запуска контейнерами.
- Для разработки без Docker: Go версии из `backend/go.mod` (Go 1.26.4 или новее), Node.js 22+, npm, PostgreSQL и Redis.

## Полный запуск в контейнерах

Из корня проекта:

```sh
docker compose up --build
```

Откройте <http://localhost:8081>. API доступен через gateway, например <http://localhost:8081/api/get-items>. Внешние порты PostgreSQL и Redis — `5433` и `6379`.

Остановить контейнеры:

```sh
docker compose down
```

Удалить также данные PostgreSQL:

```sh
docker compose down -v
```

Compose использует значения по умолчанию для локальной разработки (`app/app/app`). При необходимости создайте в корне `.env` и переопределите переменные из таблицы ниже. Не используйте эти значения по умолчанию в production.

### Сервисы Compose

| Сервис | Назначение | Порт на хосте |
| --- | --- | --- |
| `nginx` | Входная точка, UI и API reverse proxy | `8081` (настраивается `HTTP_PORT`) |
| `frontend` | Собранная React SPA | Только внутренняя сеть Compose |
| `backend` | Go API | Только внутренняя сеть Compose |
| `migrate` | Ручной одноразовый runner схемы PostgreSQL, профиль `tools` | Не публикуется |
| `postgres` | Основная база, данные в volume `postgres_data` | `5433` (настраивается `POSTGRES_PORT`) |
| `redis` | Зависимость backend, проверяемая при запуске | `6379` (настраивается `REDIS_PORT`) |

Backend ждёт успешной проверки здоровья PostgreSQL и Redis перед запуском. Пересобрать изменённые образы можно командой `docker compose up --build`.

## Миграции базы данных

Каталог `migrations/` подготовлен для SQL-миграций `golang-migrate`: каждая версия состоит из пары `*.up.sql` и `*.down.sql`. Сейчас каталог пустой намеренно: текущий backend и таблица `items` — тестовый каркас, поэтому схема заглушки не становится стартовой схемой будущего продукта.

Когда появится первая схема реального backend, создайте пару файлов по инструкции в [migrations/README.md](migrations/README.md), затем примените миграции к Compose PostgreSQL:

```sh
docker compose up -d postgres
docker compose --profile tools run --rm migrate
```

Команда runner ждёт готовности PostgreSQL и применяет все новые `up` миграции. Для локальной базы без Docker используйте установленный `migrate` и строку подключения к `localhost`. Миграционный runner вручную запускается до новой версии backend; обычный `docker compose up` пока сохраняет прежний запуск тестовой заглушки.

При переходе на реальный backend перенесите его DDL из startup-кода в начальную миграцию и отключите создание/сброс таблиц на старте приложения. Не включайте `RESET_DB=true` при использовании миграций.

## Локальная разработка без Docker

Установите и запустите PostgreSQL и Redis локально, затем создайте базу и пользователя либо используйте уже имеющиеся. Скопируйте шаблон настроек:

```sh
cp .env.example .env
```

Для полностью локальных PostgreSQL/Redis стандартный адрес PostgreSQL в `.env` должен быть `localhost:5432` (поправьте `DATABASE_URL`, если у вас другой порт). Если используете PostgreSQL из Compose, оставьте `localhost:5433` из `.env.example`.

Значения `DATABASE_URL` должны соответствовать локальной настройке PostgreSQL. При каждом старте backend автоматически создаёт схему и запускает seed-данные. `RESET_DB=true` удаляет таблицы при старте — включайте только когда нужно сбросить локальные данные.

Запустите backend в первом терминале:

```sh
cd backend
go run .
```

Запустите frontend во втором:

```sh
cd frontend
npm ci
npm run dev
```

Откройте <http://localhost:5173>. Vite проксирует запросы `/api` на `http://localhost:8080`, поэтому отдельная настройка CORS для браузера не нужна.

### Разработка с контейнерными PostgreSQL и Redis

Если Go и Node.js установлены локально, а Docker нужен только для зависимостей:

```sh
docker compose up -d postgres redis
```

Затем запустите backend и frontend командами выше. Для локального backend используйте `DATABASE_URL` с портом `5433`, который Compose публикует на хост:

```dotenv
DATABASE_URL=postgres://app:app@localhost:5433/app?sslmode=disable
REDIS_ADDR=localhost:6379
```

## Сборка и запуск вручную

Собрать frontend:

```sh
cd frontend
npm ci
npm run build
```

Проверить production-сборку Vite локально:

```sh
npm run preview
```

Собрать backend:

```sh
cd backend
go build -o perkly .
./perkly
```

Для ручного production-развёртывания настройте nginx по примеру `nginx/default.conf`, заменив имена upstream на адреса ваших frontend и backend.

## Конфигурация

| Переменная | Где используется | По умолчанию в Compose | Описание |
| --- | --- | --- | --- |
| `HTTP_PORT` | Compose | `8081` | Порт входного nginx на хосте |
| `POSTGRES_USER` | Compose / PostgreSQL | `app` | Пользователь БД |
| `POSTGRES_PASSWORD` | Compose / PostgreSQL | `app` | Пароль БД |
| `POSTGRES_DB` | Compose / PostgreSQL | `app` | Имя БД |
| `POSTGRES_PORT` | Compose | `5433` | Порт PostgreSQL на хосте |
| `DATABASE_URL` | Backend | Собирается из параметров выше | Строка подключения; при локальном запуске backend указывает на `localhost` |
| `REDIS_ADDR` | Backend | `redis:6379` в Compose | Адрес Redis; для локального запуска — `localhost:6379` |
| `REDIS_PASSWORD` | Backend / Compose | пустая строка | Пароль Redis, если задан |
| `REDIS_DB` | Backend / Compose | `0` | Номер Redis DB |
| `REDIS_PORT` | Compose | `6379` | Порт Redis на хосте |
| `RESET_DB` | Backend / Compose | `false` | Удалить таблицы при старте backend |

## API

Маршруты регистрируются в `backend/routers`. Текущие используемые фронтендом endpoint:

- `GET /api/get-items` — получить список товаров.
- `POST /api/add-item` — добавить товар.

Локально обращайтесь к ним через Vite (`http://localhost:5173/api/...`) или напрямую к backend (`http://localhost:8080/api/...`). В контейнерном режиме используйте gateway (`http://localhost:8081/api/...`).

## Структура репозитория

```text
.
├── backend/
│   ├── config/       # Переменные окружения
│   ├── database/     # PostgreSQL и Redis подключения, схема
│   ├── routers/      # HTTP API
│   ├── seed/         # Начальные данные
│   ├── utils/        # Общие функции
│   ├── Dockerfile    # Go builder и компактный runtime
│   └── main.go       # Запуск приложения
├── frontend/
│   ├── src/          # React приложение
│   ├── Dockerfile    # Vite builder и nginx runtime
│   └── nginx.conf    # SPA fallback для клиентских маршрутов
├── nginx/
│   └── default.conf  # Gateway: UI и API proxy
├── migrations/       # Версионируемые SQL up/down миграции
├── docker-compose.yml
└── README.md
```
