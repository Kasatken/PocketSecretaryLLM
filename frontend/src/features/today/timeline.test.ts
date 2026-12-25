import assert from 'node:assert/strict'
import { test } from 'node:test'
import { clock } from '../../lib/dates'
import type { CalEvent } from '../calendar/event'
import { buildTimeline, type Row } from './timeline'

const at = (h: number, m = 0) => new Date(2026, 11, 25, h, m)
const ev = (title: string, from: Date, to: Date, extra: Partial<CalEvent> = {}): CalEvent => ({
  id: title, title, start: from, end: to, allDay: false, tone: 0, done: false, isBreak: false, recurring: false, ...extra,
})
const text = (rows: Row[]) =>
  rows.map((r) => (r.kind === 'event' ? `${r.event.title}:${r.state}` : r.kind === 'gap' ? `окно ${clock(r.from)}–${clock(r.to)}` : 'сейчас')).join(' | ')

test('день посередине: сделанное свёрнуто, незакрытое видно, впереди — окна и дела', () => {
  const t = buildTimeline(
    [
      ev('Пробежка', at(8), at(8, 40), { done: true }),
      ev('Планёрка', at(9, 30), at(10)),
      ev('Чай', at(10), at(10, 10), { isBreak: true }),
      ev('Обед', at(12, 30), at(13, 30)),
      ev('Созвон', at(14, 30), at(15)),
      ev('Кино', at(19), at(21)),
    ],
    at(12, 7),
    at(22),
  )
  assert.equal(text(t.rows), 'Планёрка:missed | сейчас | Обед:next | окно 13:30–14:30 | Созвон:next | окно 15:00–19:00 | Кино:next | окно 21:00–22:00')
  assert.deepEqual(t.done.map((e) => e.title), ['Пробежка'])
  assert.equal(t.left, 3)
  assert.equal(t.free, 15 + 60 + 240 + 60)
  assert.equal(t.next?.title, 'Обед')
})

test('идущее дело: отметка «сейчас» после него, свободное время — с его конца', () => {
  const t = buildTimeline([ev('Воркшоп', at(11), at(13))], at(12), at(22))
  assert.equal(text(t.rows), 'Воркшоп:now | сейчас | окно 13:00–22:00')
  assert.equal(t.current?.title, 'Воркшоп')
  assert.equal(t.free, 540)
})

test('пересечения не дают отрицательных окон', () => {
  const t = buildTimeline([ev('А', at(13), at(16)), ev('Б', at(14), at(15)), ev('В', at(16, 10), at(17))], at(12, 50), at(17))
  assert.equal(text(t.rows), 'сейчас | А:next | Б:next | В:next')
  assert.equal(t.free, 10)
})

test('пустой день и поздний вечер', () => {
  assert.equal(text(buildTimeline([], at(9), at(22)).rows), 'сейчас | окно 09:00–22:00')
  assert.equal(text(buildTimeline([], at(23), at(22)).rows), 'сейчас')
})

test('сделанное раньше срока уходит из списка, но его время остаётся занятым', () => {
  const t = buildTimeline([ev('Отчёт', at(14), at(15), { done: true }), ev('Кино', at(19), at(21))], at(13), at(22))
  assert.equal(text(t.rows), 'сейчас | окно 13:00–14:00 | окно 15:00–19:00 | Кино:next | окно 21:00–22:00')
  assert.deepEqual(t.done.map((e) => e.title), ['Отчёт'])
})
