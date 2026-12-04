import { BrowserRouter, Routes, Route } from "react-router-dom"
import App from "./App"

// Главная страница на /. Новая страница, значит новый Route
export default function MainRouter() {
    return (
        <BrowserRouter>
            <Routes>
                <Route path="/" element={<App />} />
            </Routes>
        </BrowserRouter>
    )
}
