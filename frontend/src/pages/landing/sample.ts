import { addDays, clockOf, dayKey } from '../../lib/dates'
import type { Draft } from '../../features/capture/capture'
import { minuteOf } from '../../features/capture/draft'

/** Дело на образце дня. mine — его добавил посетитель (или показ). */
export type Item = { id: string; title: string; day?: string; start: number; minutes: number; tone: number; mine?: boolean }

/** Обычный день, вокруг которого раскладывается то, что напишет посетитель. */
export const SAMPLE: Item[] = [
  { id: 'run', title: 'Пробежка', start: 8 * 60, minutes: 40, tone: 10 },
  { id: 'plan', title: 'Планёрка', start: 10 * 60, minutes: 30, tone: 9 },
  { id: 'lunch', title: 'Обед с Машей', start: 13 * 60, minutes: 60, tone: 5 },
  { id: 'review', title: 'Ревью макетов', start: 16 * 60 + 30, minutes: 90, tone: 6 },
  { id: 'english', title: 'Английский', start: 19 * 60, minutes: 60, tone: 1 },
]

export const tomorrow = () => dayKey(addDays(new Date(), 1))

const WINDOW: Record<string, [number, number]> = {
  morning: [8, 12], lunch: [12, 15], day: [12, 18], afternoon: [14, 18], evening: [18, 23], late: [21, 24], night: [22, 24],
}

/** Ставит разобранное дело в образец дня. То же, но с настоящими занятыми часами, делает сервер (backend/planner). */
export function place(d: Draft, items: Item[], id: string): Item {
  const day = d.date ?? d.until ?? tomorrow()
  const minutes = d.duration || d.guess || 60
  const base = { id, title: d.title, day, minutes, tone: d.high ? 11 : 2, mine: true }
  if (d.all_day) return { ...base, start: -1 }
  if (d.time) return { ...base, start: minuteOf(d.time) }

  const [from, to] = d.part ? WINDOW[d.part].map((h) => h * 60) : [d.after ? minuteOf(d.after) : 9 * 60, d.deadline ? minuteOf(d.deadline) : 22 * 60]
  const taken = items.filter((i) => !i.day || i.day === day)
  for (let start = from; start + minutes <= to; start += 15) {
    if (!taken.some((i) => i.start < start + minutes && i.start + i.minutes > start)) return { ...base, start }
  }
  return { ...base, start: from }
}

export const onDay = (items: Item[], day: string) => items.filter((i) => !i.day || i.day === day).sort((a, b) => a.start - b.start)

export const timeOf = (i: Item) => (i.start < 0 ? '' : clockOf(i.start))
