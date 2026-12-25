import { MINUTE } from '../../lib/dates'
import type { CalEvent } from '../calendar/event'

/** Строка дня: дело, свободное окно или отметка «сейчас». */
export type Row =
  | { kind: 'event'; event: CalEvent; state: 'missed' | 'now' | 'next' }
  | { kind: 'gap'; from: Date; to: Date; minutes: number }
  | { kind: 'now'; at: Date }

export type Timeline = {
  allDay: CalEvent[]
  /** Сделанное, в том числе раньше срока: оно уже в кармане, а не в списке. */
  done: CalEvent[]
  rows: Row[]
  /** Дела, которые ещё предстоят (без перерывов). */
  left: number
  /** Свободные минуты до конца дня. */
  free: number
  current: CalEvent | undefined
  next: CalEvent | undefined
}

/** Окна короче получаса не показываем: в них всё равно ничего не поставить. */
const MIN_GAP = 30 * MINUTE

export function buildTimeline(events: CalEvent[], now: Date, dayEnd: Date): Timeline {
  const allDay = events.filter((e) => e.allDay)
  const timed = events.filter((e) => !e.allDay)
  const done = timed.filter((e) => e.done && !e.isBreak)
  // Прошедший перерыв никого не интересует: его не надо ни отмечать, ни переносить.
  const visible = timed.filter((e) => !(e.isBreak && (e.done || e.end <= now)) && !(e.done && e.end <= now))

  const rows: Row[] = []
  let free = 0
  let marked = false
  // До какого момента время уже занято; свободное считаем только впереди.
  let busyUntil = roundUp(now)
  const mark = () => {
    if (!marked) rows.push({ kind: 'now', at: now })
    marked = true
  }
  const gap = (until: Date) => {
    const ms = until.getTime() - busyUntil.getTime()
    if (ms <= 0) return
    free += ms
    if (ms >= MIN_GAP) rows.push({ kind: 'gap', from: busyUntil, to: until, minutes: Math.round(ms / MINUTE) })
  }

  for (const event of visible) {
    if (event.end <= now) {
      rows.push({ kind: 'event', event, state: 'missed' })
      continue
    }
    if (event.start > now) {
      mark()
      gap(event.start)
    }
    // Время сделанного раньше срока в календаре всё ещё занято: окно его не захватывает.
    if (!event.done) rows.push({ kind: 'event', event, state: event.start <= now ? 'now' : 'next' })
    if (event.start <= now) mark()
    if (event.end > busyUntil) busyUntil = event.end
  }
  mark()
  gap(dayEnd)

  const ahead = visible.filter((e) => !e.done && !e.isBreak && e.end > now)
  return {
    allDay,
    done,
    rows,
    left: ahead.length,
    free: Math.round(free / MINUTE),
    current: ahead.find((e) => e.start <= now),
    next: ahead.find((e) => e.start > now),
  }
}

function roundUp(d: Date): Date {
  const step = 15 * MINUTE
  return new Date(Math.ceil(d.getTime() / step) * step)
}
