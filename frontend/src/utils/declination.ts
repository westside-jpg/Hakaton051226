// Склонение слов: declinationWord(5, "запись", "записи", "записей")
export function declinationWord(n: number, one: string, two: string, many: string): string {
    const absN = Math.abs(n)
    const lastTwoDigits = absN % 100

    if (lastTwoDigits >= 11 && lastTwoDigits <= 14) {
        return many
    }

    switch (absN % 10) {
        case 1:
            return one
        case 2:
        case 3:
        case 4:
            return two
        default:
            return many
    }
}
