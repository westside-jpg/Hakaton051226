import { useEffect, useState } from "react"
import { Toaster, toast } from "sonner"
import ItemCard from "./components/ItemCard"
import { declinationWord } from "./utils/declination"
import type { Item } from "./types"

// Пример страницы. Показывает путь фронт -> бэк -> база, потом заменить на свой интерфейс
export default function App() {
    const [items, setItems] = useState<Item[]>([])
    const [title, setTitle] = useState("")

    const GetItems = async () => {
        try {
            const response = await fetch("http://localhost:8080/api/get-items")
            const data = await response.json()

            if (response.ok) {
                setItems(data["items"] || [])
            } else {
                toast.error(data["error"])
            }
        } catch (err) {
            console.log("Ошибка сервера: ", err)
            toast.error("Ошибка сервера")
        }
    }

    const AddItem = async () => {
        if (title.trim() === "") return

        try {
            const response = await fetch("http://localhost:8080/api/add-item", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ title: title }),
                credentials: "include"
            })
            const data = await response.json()

            if (response.ok) {
                setTitle("")
                GetItems()
            } else {
                toast.error(data["error"])
            }
        } catch (err) {
            console.log("Ошибка сервера: ", err)
            toast.error("Ошибка сервера")
        }
    }

    useEffect(() => {
        GetItems()
    }, [])

    return (
        <div className="mx-auto max-w-xl p-6">
            <Toaster position="top-center" />

            <p className="font-extrabold text-[48px] leading-none mb-2">Каркас работает</p>
            <p className="text-[#727171] mb-6">
                {items.length} {declinationWord(items.length, "запись", "записи", "записей")} в базе
            </p>

            <div className="flex flex-row gap-3 mb-6">
                <input
                    className="flex-1 border-2 border-[#A2A2A2] rounded-full px-6 py-3 text-lg"
                    value={title}
                    onChange={(e) => setTitle(e.target.value)}
                    onKeyDown={(e) => e.key === "Enter" && AddItem()}
                    placeholder="Что-нибудь записать в базу"
                />
                <button
                    className="bg-black text-white rounded-full px-8 py-3 text-lg
                        transition-all duration-200 active:scale-95 cursor-pointer"
                    onClick={AddItem}
                >
                    Добавить
                </button>
            </div>

            <div className="flex flex-col gap-3">
                {items.map((item) => (
                    <ItemCard key={item.id} item={item} />
                ))}
            </div>
        </div>
    )
}
