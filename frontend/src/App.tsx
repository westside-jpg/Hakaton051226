import { useState } from "react"

const API_URL = import.meta.env.VITE_RECOMMENDATION_API_URL || "/api/demand/baseline"

type ResultFile = { blob: Blob; name: string }

function getLocalDate() {
  const date = new Date()
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, "0")
  const day = String(date.getDate()).padStart(2, "0")
  return `${year}-${month}-${day}`
}

function downloadResult(result: ResultFile) {
  const url = URL.createObjectURL(result.blob)
  const link = document.createElement("a")
  link.href = url
  link.download = result.name
  link.click()
  URL.revokeObjectURL(url)
}

function PageHeader() {
  return (
    <header className="page-header">
      <img className="company-logo" src="/images/logo.svg" alt="Вжух и Суши" />
      <h1>панель заказа продукции</h1>
    </header>
  )
}

export default function App() {
  const [orderDate, setOrderDate] = useState("")
  const [context, setContext] = useState("")
  const [salaryDay, setSalaryDay] = useState("")
  const [holiday, setHoliday] = useState("")
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [result, setResult] = useState<ResultFile | null>(null)

  const canContinue = Boolean(
    orderDate && orderDate >= getLocalDate() && !loading,
  )

  async function createRecommendation() {
    setError("")

    if (!orderDate) return setError("Укажите дату заказа.")
    if (orderDate < getLocalDate()) return setError("Дата заказа не может быть в прошлом.")

    setLoading(true)
    try {
      const response = await fetch(API_URL, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          target_date: orderDate,
          manager_instruction: context.trim(),
          salary_day: salaryDay === "" ? null : salaryDay === "true",
          holiday: holiday === "" ? null : holiday === "true",
        }),
      })
      if (!response.ok) {
        const body = await response.json().catch(() => null)
        throw new Error(body?.error || "Не удалось подготовить файл. Попробуйте ещё раз.")
      }

      const blob = await response.blob()
      if (!blob.size) throw new Error("Сервис вернул пустой файл. Проверьте отчёты.")

      const formattedDate = orderDate.split("-").reverse().join(".")
      const name = `Заказ на ${formattedDate}.xlsx`
      setResult({ blob, name })
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "Ошибка соединения. Повторите попытку.")
    } finally {
      setLoading(false)
    }
  }

  if (result) {
    return (
      <main className="page">
        <PageHeader />

        <section className="result-screen" aria-label="Файл заказа готов">
          <div className="excel-placeholder">
            <img src="/images/excel.png" alt="Excel" />
          </div>
          <p className="result-filename">{result.name}</p>
          <button
            className="primary-button result-button"
            onClick={() => downloadResult(result)}
          >
            Скачать файл
          </button>
          <button className="back-button" onClick={() => setResult(null)}>Вернуться к загрузке</button>
        </section>
      </main>
    )
  }

  return (
    <main className="page">
      <PageHeader />

      <form className="order-form" onSubmit={(event) => {
        event.preventDefault()
        void createRecommendation()
      }}>
        <label className="date-label" htmlFor="order-date">Напишите дату для заказа</label>
        <input
          id="order-date"
          className="date-input"
          type="date"
          min={getLocalDate()}
          value={orderDate}
          onChange={(event) => setOrderDate(event.target.value)}
          required
        />

        <label className="context-label" htmlFor="context">Дополнительная информация для заказа</label>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <label className="context-label">
            День выплаты зарплаты
            <select className="context-input" value={salaryDay} onChange={(event) => setSalaryDay(event.target.value)}>
              <option value="">Не знаю</option>
              <option value="true">Да</option>
              <option value="false">Нет</option>
            </select>
          </label>
          <label className="context-label">
            Праздничный день
            <select className="context-input" value={holiday} onChange={(event) => setHoliday(event.target.value)}>
              <option value="">Не знаю</option>
              <option value="true">Да</option>
              <option value="false">Нет</option>
            </select>
          </label>
        </div>
        <textarea
          id="context"
          className="context-input"
          placeholder="Начните вводить дополнительную информацию..."
          value={context}
          maxLength={500}
          onChange={(event) => setContext(event.target.value)}
        />

        {error && <p className="form-error" role="alert">{error}</p>}

        <button className="primary-button continue-button" type="submit" disabled={!canContinue}>
          {loading ? "Подождите..." : "Продолжить"}
        </button>
      </form>
    </main>
  )
}
