import assert from 'node:assert/strict'
import { test } from 'node:test'
import { complete, dayLabel, timeLabel } from './draft'

const now = new Date(2026, 11, 25, 12)
const slot = { date: '2026-12-25', time: '14:00', duration: 45 }

test('заготовка подставляет день и время, если о них не сказано', () => {
  const d = complete({ title: 'Позвонить', guess: 15 }, slot, undefined)
  assert.equal(d.date, '2026-12-25')
  assert.equal(d.time, '14:00')
  assert.equal(d.duration, undefined, 'звонок на 15 минут не растягиваем на всё окно')
})

test('дело длиннее окна ужимается до окна', () => {
  assert.equal(complete({ title: 'Отчёт', guess: 90 }, slot, undefined).duration, 45)
})

test('сказанное словами важнее заготовки, а правка — важнее слов', () => {
  const said = complete({ title: 'Созвон', date: '2026-12-26', time: '10:00' }, slot, undefined)
  assert.equal(said.date, '2026-12-26')
  assert.equal(said.time, '10:00')
  assert.equal(complete(said, slot, { time: '11:30' }).time, '11:30')
})

test('подписи', () => {
  assert.equal(dayLabel({ title: '', date: '2026-12-26' }, now), 'завтра')
  assert.equal(dayLabel({ title: '', date: '2026-12-30' }, now), 'в среду')
  assert.equal(dayLabel({ title: '', date: '2026-12-28', flexible: true }, now), 'в понедельник или позже')
  assert.equal(dayLabel({ title: '', until: '2027-01-01' }, now), 'до 1 января')
  assert.equal(timeLabel({ title: '', time: '15:00', duration: 30 }), '15:00–15:30')
  assert.equal(timeLabel({ title: '', time: '23:30', guess: 60 }), '23:30–00:30')
  assert.equal(timeLabel({ title: '', part: 'evening' }), 'вечером')
  assert.equal(timeLabel({ title: '' }), 'подберу время')
})
