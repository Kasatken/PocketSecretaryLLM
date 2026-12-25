import assert from 'node:assert/strict'
import { beforeEach, test } from 'node:test'
import { onScreen, type ApiEvent } from './event'

// Хранилищу нужны от браузера только эти двое.
Object.assign(globalThis, { window: globalThis, document: Object.assign(new EventTarget(), { visibilityState: 'visible' }) })
const { eventsOn, getEvent, hide, insertEvents, loadRange, optimistic, patchEvent } = await import('./store')

const raw = (title: string, completed = false): ApiEvent => ({ id: 'x', title, start: '2026-12-25T10:00:00+03:00', end: '2026-12-25T11:00:00+03:00', all_day: false, completed })
const DAY = new Date(2026, 11, 25)
const NEXT = new Date(2026, 11, 26)

/** Сервер, который ответит, когда скажут. */
function server() {
  let answer!: (events: ApiEvent[]) => void
  globalThis.fetch = ((url: string) =>
    url.includes('overlays') ? Promise.resolve(Response.json({ overlays: [] })) : new Promise((resolve) => (answer = (events) => resolve(Response.json({ linked: true, events }))))) as typeof fetch
  return (events: ApiEvent[]) => answer(events)
}
const soon = () => new Promise((r) => setTimeout(r, 5))

beforeEach(async () => {
  await soon()
  insertEvents([raw('Созвон')])
  await soon()
})

test('переименование не трогает время и день', async () => {
  await optimistic('x', onScreen({ title: 'Созвон с Аней', start: undefined, end: undefined }), async () => undefined)
  const e = getEvent('x')!
  assert.equal(e.title, 'Созвон с Аней')
  assert.equal(e.start.getTime(), new Date('2026-12-25T10:00:00+03:00').getTime())
  assert.deepEqual(eventsOn('2026-12-25').map((x) => x.id), ['x'])
})

test('ответ, запрошенный до правки, её не откатывает', async () => {
  const answer = server()
  const loading = loadRange(DAY, NEXT, true)
  await soon()
  await optimistic('x', { title: 'Новое имя' }, async () => undefined)
  answer([raw('Созвон')])
  await loading
  assert.equal(getEvent('x')!.title, 'Новое имя')

  const fresh = server()
  const again = loadRange(DAY, NEXT, true)
  await soon()
  fresh([raw('Имя из Google')])
  await again
  assert.equal(getEvent('x')!.title, 'Имя из Google', 'а более поздний ответ — принимаем')
})

test('две правки подряд уходят по очереди, отказ возвращает только своё', async () => {
  const order: string[] = []
  const first = optimistic('x', { tone: 7 }, async () => {
    await soon()
    order.push('цвет')
    throw new Error('сервер отказал')
  })
  const second = optimistic('x', { done: true }, async () => void order.push('отметка'))
  await assert.rejects(first)
  await second
  assert.deepEqual(order, ['цвет', 'отметка'])
  assert.equal(getEvent('x')!.done, true)
  assert.notEqual(getEvent('x')!.tone, 7)
})

test('удалённое дело не воскресает от запоздавших ответов', async () => {
  const answer = server()
  const loading = loadRange(DAY, NEXT, true)
  await soon()
  const removal = hide('x')
  patchEvent(raw('Созвон'))
  assert.equal(getEvent('x'), undefined)
  removal.finish()
  answer([raw('Созвон')])
  await loading
  assert.equal(getEvent('x'), undefined)
})
