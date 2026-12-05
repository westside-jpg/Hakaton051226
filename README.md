# Автозаказ продукции

Прототип рассчитывает базовый прогноз продаж по истории из Excel. Backend пока содержит один рабочий API-сценарий и не подключается к базе данных или Redis.

## Запуск

### Docker Compose

```sh
docker compose up --build
```

Приложение доступно на <http://localhost:8081>. Порт gateway можно переопределить через `HTTP_PORT` в `.env`.

### Локальный запуск

Для backend нужен Go версии из `backend/go.mod`; для frontend — Node.js 22+ и npm.

```sh
cd backend
go run .
```

В отдельном терминале:

```sh
cd frontend
npm ci
npm run dev
```

Frontend доступен на <http://localhost:5173> и проксирует `/api` на backend `localhost:8080`.

## API

### `POST /api/demand/baseline`

Принимает `multipart/form-data`:

| Поле | Тип | Описание |
| --- | --- | --- |
| `file` | `.xlsx` файл | Книга продаж; данные читаются со второго листа |
| `target_date` | `YYYY-MM-DD` | Дата, для которой строится прогноз |

На втором листе обязательны столбцы `date`, `sku`, `qty`. `DOW` не используется, день недели берётся из даты. Дополнительные столбцы игнорируются. Для каждой позиции прогнозируется среднее количество продаж за предыдущие даты с тем же днём недели.

Пример:

```sh
curl -X POST http://localhost:8080/api/demand/baseline \
  -F 'target_date=2027-01-01' \
  -F 'file=@/path/to/sales.xlsx'
```

Ответ:

```json
{
  "items": [
    {
      "position": "Ролл",
      "quantity": 12.5,
      "reason": ""
    }
  ]
}
```

`quantity` — прогноз продаж, не готовое количество заказа: остатки, товар в пути, списания и другие факторы пока не учитываются. Поле `reason` зарезервировано для будущего объяснения расчёта.

## Проверка расчёта

Из папки `backend`:

```sh
GO111MODULE=off go test ./demand -v
```

Проверить расчёт на своей книге и вывести все базовые значения:

```sh
SALES_XLSX='/path/to/sales.xlsx' TARGET_DATE='2027-01-01' \
  GO111MODULE=off go test ./demand -run TestRealWorkbook -v
```
