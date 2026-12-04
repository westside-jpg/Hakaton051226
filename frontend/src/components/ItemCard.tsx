import type { Item } from "../types"

interface ItemCardProps {
    item: Item
}

export default function ItemCard({ item }: ItemCardProps) {
    return (
        <div className={`flex flex-row justify-between items-center bg-[#E4E2E2]
            rounded-3xl px-6 py-4`}>
            <p className="font-semibold text-[#4E4E4E] text-xl">{item.title}</p>
            <p className="text-[#727171] text-sm">
                {new Date(item.created_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
            </p>
        </div>
    )
}
