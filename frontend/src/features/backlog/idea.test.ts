import assert from 'node:assert/strict'
import { test } from 'node:test'
import { parseIdea } from './idea'

test('метка вынимается из текста, у одной метки один цвет', () => {
  const a = parseIdea('Поменять резину #быт')
  assert.equal(a.body, 'Поменять резину')
  assert.equal(a.tag, 'Быт')
  assert.equal(parseIdea('#быт разобрать балкон').color_id, a.color_id)
  assert.equal(parseIdea('балкон #БЫТ', [{ tag: 'Быт', color_id: '5' }]).color_id, '5')
})

test('без метки текст остаётся как есть, решётка внутри слова — не метка', () => {
  assert.deepEqual(parseIdea('выучить C#'), { body: 'выучить C#', tag: '', color_id: '10' })
  assert.equal(parseIdea('позвонить в кв. 5#2').tag, '')
})
