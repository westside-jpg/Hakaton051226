# Project handoff / conversation recap

This document gives a new AI assistant the project context and current implementation state. The repository code is authoritative if this recap and older chat messages differ.

## Business goal

The hackathon partner is «Вжух и Суши», a sushi and ready-meal chain. Stores currently make advance orders for products from an internal production shop by checking 1C stock and recent sales, mostly the prior one or two weeks. The prototype should recommend what each store should order for a selected date; a manager reviews or adjusts the recommendation. Business goals are fewer writeoffs while maintaining sales. A later output may need to become a 1C/importable delivery note.

The example operating scenario from the partner brief: a manager on Monday prepares an order for Wednesday; delivery arrives early, and some products last about 12 hours. The calculation should use only information known when the order was placed. Later sales/writeoffs can be used to evaluate a past recommendation, but must not leak into its forecast.

## Product and factor model discussed

The desired process has three parts:

1. **Inputs:** daily sales, store/product identity, weekday, weather forecast, inventory, inbound stock, shelf life, and known events.
2. **Forecast and order calculation:** estimate demand, apply supported event effects, then account for inventory and waste/stockout tradeoffs.
3. **Output:** an understandable manager-facing table and eventually an importable 1C workbook/order.

Useful candidate factors for this business:

- Promotions: discount, combo, affected products, dates, channel, campaign scale.
- Marketing: push/SMS/influencer/outdoor campaign and affected stores/products.
- Local events near a store: match, concert, fair, expected attendance.
- Holidays and adjacent days/long weekends.
- Payroll/advance days when their dates are known.
- Large preorders/catering orders, which should be represented as known demand rather than a vague uplift.
- Operational changes such as opening hours or temporary closure; these should be separated from customer demand.
- Menu/product launch or availability changes.

Calendar dates such as holidays/payroll can be objective if sourced from a calendar. The subjective part is often a manager-entered event or an uncertain estimate of that event’s effect. Record factors structurally (type, date range, store, product scope, source, and confidence) instead of only as free text. Learn impact from history where possible; do not make up a coefficient for an event with no evidence.

Inventory and stockouts matter: sales can understate demand when stock ran out. For order quantity, use on-hand usable stock, inbound goods, reservations, shelf life, and an explicit balance between lost sales and waste. A useful high-level form is:

```text
order quantity = max(0, target stock for the service level - usable stock position)
```

The sales forecast and the inventory/order policy are separate decisions.

## Statistical model / AI discussion

- The current calculation is **not GLM**. It is an arithmetic mean of past sales for the same SKU and weekday.
- A future count model could start with Poisson GLM; compare against a negative-binomial model if counts are more variable than Poisson permits. Features could include weekday, weather, promotion, holiday/payroll and interactions. Validate by backtesting dates while using only data known at the simulated order cutoff.
- GLM is a statistical model, not an LLM. Quantities should be calculated by deterministic, validated code. An LLM can later turn structured inputs/results into a natural-language reason, and perhaps parse manager notes into structured candidate factors, but should not invent order quantities.
- For Python/Go integration, options discussed: (a) fit in Python and export coefficients to JSON, then compute the GLM prediction in Go; (b) keep Python as a long-running HTTP service for prediction; (c) launch a Python subprocess with JSON stdin/stdout only for one-off/batch work. Spawning Python once per API request is a poor online pattern. A pure-Go GLM package was found but appears old (last published around 2020); Gonum provides numerical building blocks, not a simple turnkey GLM API in the documentation reviewed.
- OpenAI API Chat Completions are normally billed separately from ChatGPT subscriptions; some eligible Pro/Business subscribers may claim promotional API credits. Always verify current prices/eligibility before budgeting.

## Original sales workbook and baseline work

The initial workbook path supplied in chat was `/home/klewy/Hack/код/prodazhi_po_dnyam_dekabr_polnye.xlsx`. It had four sheets; the sales data were on sheet 2. Relevant columns were `date`, `sku`, `qty`, `revenue`, `discount`, `gross`; `DOW` must not be used. The data were in Excel date-serial form. The parser was built on Go’s standard ZIP/XML libraries to avoid adding an XLSX dependency.

The workbook was confirmed to cover all dates from 2026-12-01 through 2026-12-31. A run with `TARGET_DATE=2026-12-09` intentionally considered only prior rows (Dec 1–8) to avoid future leakage, so many SKU/weekday pairs had only one observation. For a retrospective run using the whole month, use a target after the month, e.g. `2027-01-01`.

Current baseline functions in `backend/demand/xlsx.go`:

- `ReadSecondSheet` / `ReadSecondSheetFromReader`: read `date`, `sku`, `qty` from worksheet 2.
- `ReadFirstSheetFromReader`: same schema from worksheet 1.
- `CalculateBaseline(sales, targetDate, lookback)`: averages observations for the target weekday strictly before the date.
- `CalculateWeekdayBaselines(sales, targetDate, lookback)`: computes SKU × weekday profiles for represented weekdays, optionally restricted to dates before the target.

Go tests live in `backend/demand/xlsx_test.go`; the real workbook integration test accepts `SALES_XLSX` and `TARGET_DATE`. The user requested these tests earlier. Current agent instructions still say do not run tests unless the user asks during the relevant task.

## Current repository implementation

The user explicitly asked to strip backend database setup and leave the demand endpoint. PostgreSQL, Redis, seed setup and demo `items` routes were removed. Compose now runs nginx, frontend, and backend only. There is no database in the current app.

Current backend structure:

- `backend/main.go`: starts Gin and registers demand routes.
- `backend/routers/demand.go`: request validation, multipart upload parsing, pipeline call, and XLSX response.
- `backend/demand/pipeline.go`: forecast model interface, enrichment stage interface, pipeline setup/run, weekday model and writeoff stage.
- `backend/demand/factors.go`: calendar/weather context, factor contract/stub, Open-Meteo provider, placeholder order-model function.
- `backend/demand/xlsx.go`: XLSX sales/writeoff parser and baseline calculations.
- `backend/demand/export.go`: creates an XLSX order file.
- `backend/prodazhi_synthetic_3_mesyaca.xlsx` and `backend/spisaniya_synthetic_3_mesyaca.xlsx`: synthetic three-month input workbooks included in the repository.

### Current HTTP endpoint (this supersedes earlier endpoint examples)

`POST /api/demand/baseline`, multipart form:

- `target_date`: required `YYYY-MM-DD`.
- `sales_file`: required `.xlsx`, second worksheet.
- `writeoffs_file`: required `.xlsx`, first worksheet.
- `manager_instruction`: optional text, max 1000 Unicode characters.
- `salary_day` and `holiday`: optional `true`/`false`; absent means unknown.

Both input worksheets require `date`, `sku`, and `qty`; extra columns are ignored, and weekday is derived from date. Each file is limited to 25 MiB. On success, the response is a downloadable workbook with `Номенклатура`, `Количество` and `Почему` columns. It is **not** JSON. The frontend’s client-side file limit is currently 20 MiB.

Example:

```sh
curl -X POST http://localhost:8080/api/demand/baseline \
  -F 'target_date=2027-01-01' \
  -F 'sales_file=@/path/to/sales.xlsx' \
  -F 'writeoffs_file=@/path/to/writeoffs.xlsx' \
  -F 'manager_instruction=Ожидается акция на роллы' \
  --output order.xlsx
```

The frontend calls the relative route `/api/demand/baseline`; Vite proxies it to `localhost:8080`. In Compose, the backend uses host networking for VPN/TUN egress, and nginx proxies to `host.docker.internal:8080` using the host-gateway mapping.

### Current pipeline behavior

`NewBaselinePipeline(WEATHER_LOCATION)` initializes:

- `model: WeekdayAverageModel{}` — same-weekday sales average strictly before target date.
- `stages: []EnrichmentStage{WriteoffHistoryStage{}}` — attaches same-weekday writeoff baseline and observation count; half the baseline is added to order quantity.
- `automaticProvider: NewOpenMeteoContextProvider(...)` — fetches city-level weather; defaults to Владивосток if `WEATHER_LOCATION` is blank. If weather lookup is unavailable or target is beyond the available forecast range, the pipeline continues with unavailable/out-of-range context.
- `factorEvaluator: GeminiFactorEvaluator` — calls Gemini using `GEMINI_API_KEY` and optional `GEMINI_MODEL`; returns bounded per-factor coefficients for available context. On error, pipeline falls back to factor multiplier 1.

`Pipeline.Run` validates model/date, gets sales forecasts, creates `Item`s, applies enrichment stages, fetches automatic context and a Gemini factor assessment, then calculates `ceil(max(0, (sales baseline + writeoff baseline / 2) * composed factor multiplier))`. Individual factors are clamped to 0.8–1.2 and their product to 0.5–1.5. The workbook exports product, final quantity, and reason; no separate multiplier column is included. On LLM failure, multiplier 1 is used. GLM is not used. No stock position is considered.

## Requirements remembered from the user

- Use Go backend and keep the system straightforward to replace/extend.
- Treat extra future spreadsheet columns as possible; current readers ignore unrecognized columns and require `date`, `sku`, `qty`.
- Baseline for every weekday is useful, while API order recommendation is for a selected date and therefore uses that target weekday.
- User asked for a “why”/reason field, especially stock-based justification, to be written by an LLM later. **The current XLSX export has only item and quantity columns; no reason/stock rationale is currently exported. Preserve this as a pending requirement and clarify the desired workbook column when implementing it.**
- The user has repeatedly asked that README and agent instructions reflect code changes; keep those documents aligned with the actual endpoint and calculations.
- Explain work in plain Russian when the user asks; project code identifiers and API paths may remain English.

## Important corrections to older chat explanations

Earlier messages described an older endpoint that accepted one `file` and returned JSON with `position`, `quantity`, and empty `reason`. That is no longer the current implementation. The current endpoint accepts two files (`sales_file`, `writeoffs_file`) plus date/optional manager note and returns an XLSX attachment. Do not copy the older JSON contract into new docs or client code unless the implementation is deliberately changed.

Also, the current class names containing “GLM” do not mean a GLM has been implemented. There is no trained model or fitted coefficient file in the repo.
