# Agent guide

## Project purpose and current state

This is a hackathon prototype for “Вжух и Суши”: recommend how much each store should order from the internal production shop for a selected date. A manager reviews the recommendation. The longer-term goal is to reduce waste without losing sales, with a possible 1C-compatible order export.

Keep the prototype small and easy to replace as partner data and requirements become clearer. Current quantity uses a weekday sales average plus half the same-weekday writeoff average. This is not a trained GLM or a finished ordering policy. Do not describe its output as a final order quantity based on inventory.

## Architecture and entry points

- `frontend/` — React 19, TypeScript, Vite, Tailwind CSS. Its UI uploads sales and writeoff workbooks and calls relative `/api/demand/baseline`.
- `backend/main.go` — starts Gin and registers the demand route. The backend intentionally has no PostgreSQL, Redis, seed-data, or demo-items setup.
- `backend/routers/demand.go` — HTTP validation, multipart upload handling, pipeline invocation, and downloadable XLSX response.
- `backend/demand/xlsx.go` — reads `date`, `sku`, and `qty` from an XLSX worksheet; derives weekday from `date`, never from `DOW`.
- `backend/demand/pipeline.go` — interchangeable model and enrichment stages. Current quantity is sales baseline plus half the writeoff baseline.
- `backend/demand/factors.go` and `backend/demand/gemini.go` — date/weather context and replaceable factor-evaluator contract; Gemini currently returns bounded multipliers.
- `backend/demand/export.go` — writes the resulting order workbook.
- `backend/prodazhi_synthetic_3_mesyaca.xlsx` and `backend/spisaniya_synthetic_3_mesyaca.xlsx` — synthetic example workbooks.
- `nginx/default.conf` — public gateway: `/api/` goes to backend via `host.docker.internal:8080`; other routes go to frontend.
- `docker-compose.yml` — nginx and frontend use the Compose bridge; backend uses Linux host networking so its egress follows host VPN/TUN routing. Public gateway defaults to port `8081`; backend listens on host port `8080`.
- `migrations/` — reserved for possible future database work; database is not part of the current application.

## Current API contract

`POST /api/demand/baseline` accepts `multipart/form-data`:

- `target_date`: required `YYYY-MM-DD` order/forecast date.
- `sales_file`: required `.xlsx`; read from the second worksheet (`sheet2.xml`).
- `writeoffs_file`: required `.xlsx`; read from the first worksheet (`sheet1.xml`).
- `manager_instruction`: optional text, maximum 1000 Unicode characters.
- `salary_day` and `holiday`: optional `true`/`false`; absent means unknown.

Both workbooks currently require columns `date`, `sku`, and `qty`. Additional columns are ignored. Each uploaded workbook is limited to 25 MiB; the request body has a combined limit. Success is a downloadable XLSX attachment with `Номенклатура`, `Количество` and `Почему` columns, not a JSON response. Rows with zero or negative quantities are omitted from the export. `GEMINI_API_KEY` is optional for local fallback; `GEMINI_MODEL` selects the Gemini model.

## Calculation behavior and limits

1. `WeekdayAverageModel` averages each SKU’s recorded sales strictly before `target_date` that have the same weekday as the target. It returns a fractional baseline and observation count.
2. `WriteoffHistoryStage` calculates same-weekday writeoff history. Half the average writeoff is added to the sales baseline.
3. `NewBaselinePipeline` builds date context and requests weather for the configured location. `WEATHER_LOCATION` defaults to Владивосток. Weather is city-level, not store-level; unavailable/out-of-range weather should not make the baseline fail.
4. `GeminiFactorEvaluator` receives available weather, weekend status, optional salary/holiday flags, and manager notes. Its multipliers are clamped and composed; if the API is unavailable, the pipeline uses multiplier 1.
5. Quantity is `ceil(max(0, (sales baseline + writeoff baseline / 2) * composed factor multiplier))`. The workbook includes the composed multiplier and explanation.

Inventory on hand, inbound stock, shelf life, stockouts/lost sales, promotions, and local events are not yet used to calculate order quantities. Holiday and payroll flags are manager supplied; treat coefficients as a bounded MVP heuristic, not inventory-aware final order policy. Keep quantity arithmetic deterministic and auditable; the LLM may only return bounded factors and reasons.

## Running locally

The checked-in `.env.example` contains safe local defaults for Compose, including the optional Gemini model and empty `GEMINI_API_KEY`. Backend has no database dependency.

```sh
cd backend && go run .
```

In another terminal:

```sh
cd frontend
npm ci
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api` to `http://localhost:8080`. For the containerized app use `docker compose up --build` and open `http://localhost:8081`.

## Change guidelines

- Keep browser API calls relative (`/api/...`) so Vite and nginx continue to route them.
- Preserve separation between HTTP validation, XLSX parsing/export, and the demand pipeline. Add a model or factor stage through the existing interfaces where practical.
- Preserve point-in-time behavior for historical evaluation: only use factors that would have been known at order time, and sales/writeoffs after the target date must not leak into its forecast.
- Keep output quantities and explanations traceable to baselines, factor values, inventory inputs, and explicit rules.
- Keep `.env.example` trackable and free of secrets. Do not reintroduce PostgreSQL/Redis initialization unless the user asks for persistence.
- Do not add or run tests unless the user asks. The user has previously asked for Go tests around the XLSX baseline; tests live in `backend/demand/xlsx_test.go`. Report build/runtime checks separately from test results.
- Update `README.md` when endpoint fields, workbook format, calculation behavior, or run commands change.
