import { createStore } from '../../lib/store'

/** Фразы, которые человек вводит часто. Хранятся в браузере — тот же ключ, что и раньше, старые шаблоны не пропадут. */
export type Template = { id: string; label: string; text: string }

const KEY = 'pocketsecret-smart-task-presets-v1'
const MAX = 24

function load(): Template[] {
  try {
    const list: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(list) ? list.filter((t): t is Template => typeof t?.id === 'string' && typeof t?.label === 'string' && typeof t?.text === 'string') : []
  } catch {
    return []
  }
}

export const templates = createStore<Template[]>(load())

templates.subscribe(() => {
  try {
    localStorage.setItem(KEY, JSON.stringify(templates.get()))
  } catch {
    /* приватный режим: шаблоны проживут до закрытия вкладки */
  }
})

export function saveTemplate(text: string): boolean {
  const t = text.trim()
  if (!t || templates.get().length >= MAX || templates.get().some((x) => x.text === t)) return false
  const label = t.split('\n')[0].slice(0, 60)
  templates.set((list) => [{ id: `t${Date.now().toString(36)}`, label, text: t }, ...list])
  return true
}

export const removeTemplate = (id: string) => templates.set((list) => list.filter((t) => t.id !== id))
