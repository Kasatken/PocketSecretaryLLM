import assert from 'node:assert/strict'
import { test } from 'node:test'
import { columnsFor, daysOf, toEvent, withSpaces, type ApiEvent, type Overlay } from './event'

const ev = (id: string, start: string, end: string, extra: Partial<ApiEvent> = {}) =>
  toEvent({ id, title: id, start: `2026-12-25T${start}:00+03:00`, end: `2026-12-25T${end}:00+03:00`, all_day: false, ...extra })

test('событие на весь день занимает ровно один день', () => {
  // Google отдаёт даты, а сервер — ещё и полночь UTC, которая в Москве уже 03:00 следующего часа суток.
  const e = toEvent({ id: 'a', title: 'ДР', start: '2026-12-28T00:00:00Z', end: '2026-12-29T00:00:00Z', all_day: true, day: '2026-12-28', end_day: '2026-12-29' })
  assert.deepEqual(daysOf(e), ['2026-12-28'])
})

test('событие до полуночи не задевает следующий день, а ночное — задевает', () => {
  const late = toEvent({ id: 'a', title: 'a', start: '2026-12-25T22:00:00+03:00', end: '2026-12-26T00:00:00+03:00', all_day: false })
  const night = toEvent({ id: 'b', title: 'b', start: '2026-12-25T22:00:00+03:00', end: '2026-12-26T01:00:00+03:00', all_day: false })
  assert.deepEqual(daysOf(late), ['2026-12-25'])
  assert.deepEqual(daysOf(night), ['2026-12-25', '2026-12-26'])
})

test('пересекающиеся события встают рядом, остальные — во всю ширину', () => {
  const placed = columnsFor([ev('a', '10:00', '12:00'), ev('b', '11:00', '13:00'), ev('c', '12:00', '14:00'), ev('d', '15:00', '16:00')])
  const at = Object.fromEntries(placed.map((p) => [p.event.id, `${p.column}/${p.columns}`]))
  assert.deepEqual(at, { a: '0/2', b: '1/2', c: '0/2', d: '0/1' })
})

test('перерыв узнаём по значку и убираем значок из названия', () => {
  const e = ev('☕ Чай', '12:00', '12:10')
  assert.equal(e.isBreak, true)
  assert.equal(e.title, 'Чай')
})

const overlay = (id: number, googleId: string): Overlay => ({
  proposal_id: id, space_id: 1, space_name: 'Дом', author_display_name: 'Аня', author_avatar_url: '', title: `П${id}`,
  proposed_start: '2026-12-25T10:00:00+03:00', proposed_end: '2026-12-25T11:00:00+03:00', google_event_id: googleId,
})

test('дела из пространств: метка, призрак и удалённое событие', () => {
  const list = withSpaces([ev('g1', '10:00', '11:00')], [overlay(1, 'g1@google.com'), overlay(2, ''), overlay(3, 'g3')])
  assert.equal(list.find((e) => e.id === 'g1')?.space?.spaceName, 'Дом')
  assert.equal(list.find((e) => e.id === 'space-proposal-2')?.space?.synced, false)
  assert.equal(list.length, 2, 'событие, которое человек удалил из календаря, не должно возвращаться призраком')
})
