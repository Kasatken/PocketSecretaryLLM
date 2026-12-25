/** Даты и русские подписи к ним. Неделя начинается с понедельника. */

export const MINUTE = 60_000
export const HOUR = 60 * MINUTE
export const DAY = 24 * HOUR

/** «2026-12-25» по местному времени — ключ дня во всём приложении. */
export function dayKey(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** Полночь дня по ключу. */
export function fromKey(key: string): Date {
  const [y, m, d] = key.split('-').map(Number)
  return new Date(y, m - 1, d)
}

export function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate())
}

/** Через setDate, а не прибавлением 24 часов: в день перевода часов сутки длятся 23 или 25. */
export function addDays(d: Date, n: number): Date {
  const x = new Date(d)
  x.setDate(x.getDate() + n)
  return x
}

export function addMonths(d: Date, n: number): Date {
  const first = new Date(d.getFullYear(), d.getMonth() + n, 1)
  const last = new Date(first.getFullYear(), first.getMonth() + 1, 0).getDate()
  return new Date(first.getFullYear(), first.getMonth(), Math.min(d.getDate(), last))
}

export function startOfWeek(d: Date): Date {
  return addDays(startOfDay(d), -((d.getDay() + 6) % 7))
}

export function weekDays(d: Date): Date[] {
  const start = startOfWeek(d)
  return Array.from({ length: 7 }, (_, i) => addDays(start, i))
}

/** Дни месячной сетки: полные недели, захватывающие месяц. */
export function monthDays(d: Date): Date[] {
  const start = startOfWeek(new Date(d.getFullYear(), d.getMonth(), 1))
  const last = new Date(d.getFullYear(), d.getMonth() + 1, 0)
  const out: Date[] = []
  for (let cur = start; cur <= last || out.length % 7 !== 0; cur = addDays(cur, 1)) out.push(cur)
  return out
}

export function minutesOf(d: Date): number {
  return d.getHours() * 60 + d.getMinutes()
}

export function atMinute(day: Date, minute: number): Date {
  return new Date(day.getFullYear(), day.getMonth(), day.getDate(), 0, minute)
}

export function snap(minute: number, step = 15): number {
  return Math.round(minute / step) * step
}

function pad(n: number): string {
  return String(n).padStart(2, '0')
}

// ─── Подписи ───────────────────────────────────────────────────────────────
// Форматтеры создаются один раз: каждый new Intl.DateTimeFormat стоит дороже самой подписи.

const fmt = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('ru-RU', o)
const F = {
  long: fmt({ weekday: 'long', day: 'numeric', month: 'long' }),
  dayMonth: fmt({ day: 'numeric', month: 'long' }),
  dayMonthShort: fmt({ day: 'numeric', month: 'short' }),
  weekday: fmt({ weekday: 'long' }),
  weekdayShort: fmt({ weekday: 'short' }),
  month: fmt({ month: 'long' }),
}

export const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

export const clock = (d: Date) => `${pad(d.getHours())}:${pad(d.getMinutes())}`
export const clockOf = (minute: number) => `${pad(Math.floor(minute / 60) % 24)}:${pad(minute % 60)}`

/** «Пятница, 25 декабря» */
export const longDate = (d: Date) => capitalize(F.long.format(d))
/** «25 декабря» */
export const dayMonth = (d: Date) => F.dayMonth.format(d)
/** «25 дек.» → «25 дек» */
export const dayMonthShort = (d: Date) => F.dayMonthShort.format(d).replace('.', '')
/** «пт» */
export const weekday = (d: Date) => F.weekday.format(d)
export const weekdayShort = (d: Date) => F.weekdayShort.format(d)
/** «Декабрь 2026» */
export const monthTitle = (d: Date) => `${capitalize(F.month.format(d))} ${d.getFullYear()}`

/** «21–27 декабря», «28 декабря – 3 января» */
export const rangeTitle = (a: Date, b: Date) => (a.getMonth() === b.getMonth() ? `${a.getDate()}–${dayMonth(b)}` : `${dayMonth(a)} – ${dayMonth(b)}`)

/**
 * «сегодня», «завтра», «вчера», «в среду, 30 декабря» (ближайшая неделя) или «3 января».
 * Число при дне недели обязательно: человек писал «30 декабря» и должен увидеть, что поняли именно его.
 */
export function relativeDay(d: Date, now = new Date()): string {
  const diff = Math.round((startOfDay(d).getTime() - startOfDay(now).getTime()) / DAY)
  if (diff === 0) return 'сегодня'
  if (diff === 1) return 'завтра'
  if (diff === 2) return 'послезавтра'
  if (diff === -1) return 'вчера'
  if (diff > 2 && diff < 7) return `${ON_WEEKDAY[d.getDay()]}, ${dayMonth(d)}`
  return dayMonth(d)
}

/** «до сегодня», «до завтра», «до среды», «до 3 января» — день в родительном падеже. */
export function untilDay(d: Date, now = new Date()): string {
  const diff = Math.round((startOfDay(d).getTime() - startOfDay(now).getTime()) / DAY)
  return diff > 2 && diff < 7 ? `${OF_WEEKDAY[d.getDay()]}, ${dayMonth(d)}` : relativeDay(d, now)
}

const OF_WEEKDAY = ['воскресенья', 'понедельника', 'вторника', 'среды', 'четверга', 'пятницы', 'субботы']
const ON_WEEKDAY = ['в воскресенье', 'в понедельник', 'во вторник', 'в среду', 'в четверг', 'в пятницу', 'в субботу']

/** «1 ч 30 мин», «45 мин» */
export function duration(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = Math.round(minutes % 60)
  if (!h) return `${m} мин`
  return m ? `${h} ч ${m} мин` : `${h} ч`
}

/** plural(5, 'дело', 'дела', 'дел') → «5 дел» */
export function plural(n: number, one: string, few: string, many: string): string {
  return `${n.toLocaleString('ru-RU')} ${pluralWord(n, one, few, many)}`
}

export function pluralWord(n: number, one: string, few: string, many: string): string {
  const m10 = Math.abs(n) % 10
  const m100 = Math.abs(n) % 100
  if (m100 >= 11 && m100 <= 14) return many
  if (m10 === 1) return one
  if (m10 >= 2 && m10 <= 4) return few
  return many
}

export function deviceTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? ''
  } catch {
    return ''
  }
}
