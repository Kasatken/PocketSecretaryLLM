/**
 * Упрощённый разбор фразы для витрины без сервера. Настоящий живёт на сервере (backend/quickadd)
 * и понимает гораздо больше; здесь — ровно столько, чтобы показать, как это выглядит.
 */
import type { Draft, Parsed, Span } from '../features/capture/capture'
import { addDays, dayKey } from '../lib/dates'

const WEEKDAYS: [RegExp, number][] = [
  [/(?:в|во)\s+(?:пн|понедельник)(?![а-яё])/i, 1],
  [/(?:в|во)\s+(?:вт|вторник)(?![а-яё])/i, 2],
  [/(?:в|во)\s+(?:ср|среду)(?![а-яё])/i, 3],
  [/(?:в|во)\s+(?:чт|четверг)(?![а-яё])/i, 4],
  [/(?:в|во)\s+(?:пт|пятницу)(?![а-яё])/i, 5],
  [/(?:в|во)\s+(?:сб|субботу)(?![а-яё])/i, 6],
  [/(?:в|во)\s+(?:вс|воскресенье)(?![а-яё])/i, 0],
]
const UNTIL = ['воскресенья', 'понедельника', 'вторника', 'среды', 'четверга', 'пятницы', 'субботы']
const PLAN = /распланируй|спланируй|разложи|раскидай|составь|кажд|если|успеть|сначала/i
const pad = (n: number) => String(n).padStart(2, '0')

export function parseDemo(text: string): Parsed {
  if (!text.trim()) return { ready: false, reason: 'empty', tasks: [], spans: [] }
  if (/\?\s*$/.test(text)) return { ready: false, reason: 'question', tasks: [], spans: [] }
  const spans: Span[] = []
  const tasks: Draft[] = []
  let offset = 0
  let lastDate: string | undefined
  for (const piece of text.split(/(\n|,\s+(?=(?:в|с|завтра|сегодня|потом|утром|дн[её]м|вечером|после)(?![а-яё]))|\s+потом\s+)/i)) {
    if (/^(\n|,\s+|\s+потом\s+)$/i.test(piece)) {
      offset += piece.length
      continue
    }
    const d = parseOne(piece, offset, spans, lastDate)
    offset += piece.length
    if (!d.title) continue
    lastDate = d.date
    tasks.push(d)
  }
  spans.sort((a, b) => a.from - b.from)
  if (PLAN.test(text)) return { ready: false, reason: 'planning', tasks: [], spans }
  if (!tasks.length) return { ready: false, reason: 'no_title', tasks, spans }
  return { ready: true, reason: '', tasks, spans }
}

function parseOne(piece: string, offset: number, spans: Span[], sameDay: string | undefined): Draft {
  let rest = piece
  const d: Draft = { title: '' }
  // Найденное заменяем пробелами той же длины — позиции остальных слов не съезжают.
  const take = (re: RegExp, kind: Span['kind']): RegExpMatchArray | null => {
    const m = rest.match(re)
    if (!m || m.index === undefined) return null
    spans.push({ from: offset + m.index, to: offset + m.index + m[0].length, kind })
    rest = rest.slice(0, m.index) + ' '.repeat(m[0].length) + rest.slice(m.index + m[0].length)
    return m
  }
  const today = new Date()
  const day = (n: number) => dayKey(addDays(today, n))

  const until = rest.match(/до\s+(понедельника|вторника|среды|четверга|пятницы|субботы|воскресенья)/i)
  if (until && take(/до\s+[а-яё]+/i, 'date')) d.until = day((UNTIL.indexOf(until[1].toLowerCase()) - today.getDay() + 7) % 7 || 7)
  else if (take(/послезавтра/i, 'date')) d.date = day(2)
  else if (take(/завтра/i, 'date')) d.date = day(1)
  else if (take(/сегодня/i, 'date')) d.date = day(0)
  else
    for (const [re, wd] of WEEKDAYS) {
      if (take(re, 'date')) {
        d.date = day((wd - today.getDay() + 7) % 7 || 7)
        break
      }
    }

  let m = take(/с\s+(\d{1,2})(?::(\d\d))?\s+до\s+(\d{1,2})(?::(\d\d))?/i, 'time')
  if (m) {
    const [from, to] = [hour(+m[1]) * 60 + +(m[2] ?? 0), hour(+m[3]) * 60 + +(m[4] ?? 0)]
    d.time = `${pad(Math.floor(from / 60))}:${pad(from % 60)}`
    d.duration = to > from ? to - from : 60
  } else if ((m = take(/(?:на|)\s*(полчаса|полтора часа|час(?![а-яё])|(\d{1,3})\s*(мин[а-яё]*|час[а-яё]*|ч(?![а-яё])))/i, 'duration'))) {
    const w = m[1].toLowerCase()
    d.duration = w === 'полчаса' ? 30 : w.startsWith('полтора') ? 90 : w === 'час' ? 60 : +m[2] * (/^мин/.test(m[3]) ? 1 : 60)
  }
  if (!d.time && (m = take(/(?:в\s+)?(\d{1,2}):(\d\d)|в\s+(\d{1,2})(?:\s+(утра|дня|вечера))?(?![\dа-яё])/i, 'time'))) {
    let h = m[1] ? +m[1] : hour(+m[3])
    if (m[4] === 'вечера' && h < 12) h += 12
    if (m[4] === 'утра') h = +m[3]
    if (h < 24) d.time = `${pad(h)}:${m[2] ?? '00'}`
  }
  if (!d.time) {
    if (take(/утром/i, 'part')) d.part = 'morning'
    else if (take(/после обеда/i, 'part')) d.part = 'afternoon'
    else if (take(/дн[её]м/i, 'part')) d.part = 'day'
    else if (take(/вечером/i, 'part')) d.part = 'evening'
  }
  if (take(/срочно|важно(?![а-яё])|!!+/i, 'priority')) d.high = true
  if (!d.until) d.date ??= sameDay
  if (!d.date && !d.until && (d.time || d.part)) d.date = day(d.time && +d.time.slice(0, 2) <= today.getHours() ? 1 : 0)

  const title = rest.replace(/^\s*(напомни|надо|нужно|добавь|запиши)\s+/i, '').replace(/\s+/g, ' ').replace(/^[\s,.;:-]+|[\s,.;:-]+$/g, '').replace(/\s+(в|на|с|и|к)$/i, '')
  d.title = title.charAt(0).toUpperCase() + title.slice(1)
  if (!d.duration) d.guess = guess(title)
  return d
}

const hour = (h: number) => (h >= 1 && h <= 7 ? h + 12 : h)

function guess(title: string): number {
  if (/позвон|оплат|отправ|ответить|написать/i.test(title)) return 15
  if (/созвон|купить|забрать|почитать|пробежк/i.test(title)) return 30
  if (/отч[её]т|презентац|стать|код|макет/i.test(title)) return 90
  return 60
}
