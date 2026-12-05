import { useRef, useState } from "react"

const MAX_FILE_SIZE = 20 * 1024 * 1024
const API_URL = import.meta.env.VITE_RECOMMENDATION_API_URL || "/api/demand/baseline"

type ReportFile = { file: File | null; error: string }
type ResultFile = { blob: Blob; name: string }

function validateFile(file: File | undefined): ReportFile {
  if (!file) return { file: null, error: "" }
  if (!/\.xlsx$/i.test(file.name)) {
    return { file: null, error: "Загрузите файл Excel в формате .xlsx." }
  }
  if (file.size === 0) return { file: null, error: "Этот файл пустой." }
  if (file.size > MAX_FILE_SIZE) return { file: null, error: "Размер файла не должен превышать 20 МБ." }
  return { file, error: "" }
}

function UploadBox({
  title,
  report,
  onChange,
}: {
  title: string
  report: ReportFile
  onChange: (report: ReportFile) => void
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [isDragging, setIsDragging] = useState(false)

  function chooseFile(file?: File) {
    onChange(validateFile(file))
  }

  function handleDrop(event: React.DragEvent<HTMLDivElement>) {
    event.preventDefault()
    setIsDragging(false)
    chooseFile(event.dataTransfer.files[0])
  }

  return (
    <div
      className={`upload-box ${isDragging ? "is-dragging" : ""} ${report.error ? "has-error" : ""}`}
      onDragOver={(event) => {
        event.preventDefault()
        setIsDragging(true)
      }}
      onDragLeave={() => setIsDragging(false)}
      onDrop={handleDrop}
    >
      <input
        ref={inputRef}
        type="file"
        accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        className="visually-hidden"
        onChange={(event) => chooseFile(event.target.files?.[0])}
      />

      {report.file ? (
        <div className="selected-file">
          <div className="selected-file-name">{report.file.name}</div>
          <div className="selected-file-meta">
            {(report.file.size / 1024 / 1024).toFixed(2)} МБ
            <button
              type="button"
              onClick={() => {
                chooseFile(undefined)
                if (inputRef.current) inputRef.current.value = ""
              }}
            >
              Удалить
            </button>
          </div>
        </div>
      ) : (
        <button
          className="upload-action"
          type="button"
          onClick={() => inputRef.current?.click()}
        >
          <img className="download-icon" src="/images/download.svg" alt="" />
          <span>Перетащите файл(-ы)</span>
          <span>отчёта по <strong>{title}</strong></span>
        </button>
      )}

      {report.error && <p className="upload-error">{report.error}</p>}
    </div>
  )
}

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
  const [salesReport, setSalesReport] = useState<ReportFile>({ file: null, error: "" })
  const [writeoffReport, setWriteoffReport] = useState<ReportFile>({ file: null, error: "" })
  const [context, setContext] = useState("")
  const [salaryDay, setSalaryDay] = useState("")
  const [holiday, setHoliday] = useState("")
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [result, setResult] = useState<ResultFile | null>(null)

  const canContinue = Boolean(
    orderDate && orderDate >= getLocalDate() &&
    salesReport.file && writeoffReport.file && !loading,
  )

  async function createRecommendation() {
    setError("")

    if (!orderDate) return setError("Укажите дату заказа.")
    if (orderDate < getLocalDate()) return setError("Дата заказа не может быть в прошлом.")
    if (!salesReport.file) return setError(salesReport.error || "Загрузите отчёт по продажам.")
    if (!writeoffReport.file) return setError(writeoffReport.error || "Загрузите отчёт по списаниям.")

    setLoading(true)
    try {
      const formData = new FormData()
      formData.append("target_date", orderDate)
      formData.append("sales_file", salesReport.file)
      formData.append("writeoffs_file", writeoffReport.file)
      if (context.trim()) formData.append("manager_instruction", context.trim())
      if (salaryDay) formData.append("salary_day", salaryDay)
      if (holiday) formData.append("holiday", holiday)

      const response = await fetch(API_URL, { method: "POST", body: formData })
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

        <div className="upload-grid">
          <UploadBox title="продажам" report={salesReport} onChange={setSalesReport} />
          <UploadBox title="списанию" report={writeoffReport} onChange={setWriteoffReport} />
        </div>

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
