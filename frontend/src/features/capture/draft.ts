import { clockOf, duration, fromKey, relativeDay, untilDay } from '../../lib/dates'
import type { Draft, Reason } from './capture'

/** Что именно поняли, без названий: правка руками живёт, пока фраза означает то же самое. */
export const meaning = (tasks: Draft[]) => JSON.stringify(tasks.map((t) => ({ ...t, title: '' })))

/** Заготовка из контекста: нажали на свободный час — день и время уже известны. */
export type Slot = { date: string; time?: string; duration?: number; /** Отрезок протянули мышью: длина — именно такая. */ exact?: boolean }

/** Дополняет дело заготовкой и правками человека. Сказанное словами важнее заготовки, правка важнее слов. */
export function complete(d: Draft, slot: Slot | null, edit: Partial<Draft> | undefined): Draft {
  const out = { ...d }
  // «Ужин в 19», когда в календаре выбрано 30-е, — это 30-е, а не сегодня.
  if (slot && (!out.date || out.day_guess) && !out.until) {
    out.date = slot.date
    out.day_guess = undefined
    if (!out.time && !out.part && !out.deadline && !out.after && slot.time) {
      out.time = slot.time
      if (!out.duration && slot.duration && (slot.exact || slot.duration < (out.guess ?? 60))) out.duration = slot.duration
    }
  }
  return edit ? { ...out, ...edit } : out
}

const PART: Record<NonNullable<Draft['part']>, string> = {
  morning: 'утром',
  lunch: 'в обед',
  day: 'днём',
  afternoon: 'после обеда',
  evening: 'вечером',
  late: 'перед сном',
  night: 'ночью',
}

/** На бирке мало места: день недели — двумя буквами. */
const SHORT: Record<string, string> = { понедельник: 'пн', вторник: 'вт', среду: 'ср', четверг: 'чт', пятницу: 'пт', субботу: 'сб', воскресенье: 'вс' }

export function dayLabel(d: Draft, now = new Date()): string {
  if (d.until) return `до ${untilDay(fromKey(d.until), now)}`
  if (!d.date) return 'ближайший день'
  const word = relativeDay(fromKey(d.date), now)
  return d.flexible ? `${word} или позже` : word.replace(/^во? (\S+), /, (_, day: string) => `${SHORT[day]}, `) // «ср, 30 декабря»
}

export function timeLabel(d: Draft): string {
  if (d.all_day) return 'весь день'
  if (d.time) {
    const minutes = d.duration || d.guess || 60
    return `${d.time}–${clockOf(minuteOf(d.time) + minutes)}`
  }
  if (d.deadline) return `до ${d.deadline}`
  if (d.after) return `после ${d.after}`
  if (d.part) return PART[d.part]
  return 'подберу время'
}

export const durationLabel = (d: Draft) => duration(d.duration || d.guess || 60)

export function minuteOf(hhmm: string): number {
  const [h, m] = hhmm.split(':').map(Number)
  return h * 60 + m
}

/** Почему простого разбора мало — словами, которые подсказывают следующий шаг. */
export const REASON_TEXT: Record<Reason, string> = {
  '': '',
  empty: '',
  no_title: 'Когда — понял. Что сделать?',
  planning: 'Тут надо подумать — разложу с ИИ.',
  recurring: 'Повторяющиеся дела раскладывает ИИ.',
  relative: 'Время зависит от другого дела — разберётся ИИ.',
  unclear: 'Не уверен, что понял время. Поправьте или отдайте ИИ.',
  number: 'Уточните число: это день, время или количество?',
  long: 'Целый рассказ — разложу с ИИ.',
  question: 'Я умею добавлять дела. Напишите, что нужно сделать.',
  edit: 'Перенести или удалить дело можно прямо в календаре — нажмите на него.',
}
