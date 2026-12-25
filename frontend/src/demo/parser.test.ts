import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { startParser } from './parser'

const read = (path: string) => readFileSync(new URL(path, import.meta.url))
const parse = await startParser(read('./quickadd.wasm'))
const now = new Date(2026, 11, 25, 12, 0)

type Case = { text: string; route: 'fast' | 'ai'; tasks: { title: string; date: string | null; time: string | null }[] }

test('демо понимает фразы так же, как сервер', () => {
  // Разошлось — значит, разбор на сервере поправили, а демо не пересобрали: npm run demo:parser
  const cases = JSON.parse(read('../../../backend/quickadd/testdata/corpus.json').toString()) as Case[]
  for (const c of cases) {
    const r = parse(c.text, now)
    assert.equal(r.ready, c.route === 'fast', c.text)
    if (r.ready) assert.deepEqual(r.tasks.map((t) => t.time ?? null), c.tasks.map((t) => t.time), c.text)
  }
})

test('день называют по-разному', () => {
  for (const day of ['30 декабря', '30 число', '30 числа', '30-го', '30.12', '2026-12-30', 'тридцатое декабря', 'в среду', 'в среду 30-го'])
    for (const text of [`ужин с Леной ${day} в 19 часов`, `${day} в 19 часов ужин с Леной`, `в 19 ${day} ужин с Леной`]) {
      const { tasks, ready } = parse(text, now)
      assert.deepEqual([ready, tasks[0].title, tasks[0].date, tasks[0].time], [true, 'Ужин с Леной', '2026-12-30', '19:00'], text)
    }
})
