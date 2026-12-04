# Hackathon starter

Бэк, база и Redis в докере

    docker compose up --build

Фронт отдельно

    cd frontend
    npm install
    npm run dev

Фронт http://localhost:5173
Бэк http://localhost:8080/api/get-items
Postgres localhost:5433 (app / app / app)
Redis localhost:6379

Бэк без докера (база и Redis всё равно в докере)

    docker compose up postgres redis
    cd backend
    go run .

Структура бэка
- main.go старт, подключения, CORS
- config переменные окружения
- database подключение, CreateTables, DropTables
- routers роуты, по файлу на группу
- seed стартовые данные
- utils мелкие помощники

Структура фронта
- src/App.tsx главная страница
- src/MainRouter.tsx роуты страниц
- src/components компоненты
- src/types.ts типы
- src/utils помощники
