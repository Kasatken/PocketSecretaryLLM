import { createStore, useStore } from '../lib/store'
import { transition } from '../motion/viewTransition'

/** Ткань, из которой сшит экран. Цвета каждой — в styles/tokens.css. */
export type Wash = 'forest' | 'indigo' | 'black' | 'ecru'

export const WASHES: { value: Wash; label: string; bar: string }[] = [
  { value: 'forest', label: 'Лесная', bar: '#184c35' },
  { value: 'indigo', label: 'Индиго', bar: '#273c84' },
  { value: 'black', label: 'Чёрная', bar: '#26292c' },
  { value: 'ecru', label: 'Небелёная', bar: '#e7dfcb' },
]

const KEY = 'theme'
/** Прежние темы: у кого была тёмная или светлая, останется похожая. */
const OLD: Record<string, Wash> = { dark: 'black', light: 'ecru' }

function saved(): Wash {
  try {
    const t = localStorage.getItem(KEY) ?? ''
    return WASHES.find((w) => w.value === t)?.value ?? OLD[t] ?? 'forest'
  } catch {
    return 'forest'
  }
}

const wash = createStore<Wash>(saved())
export const useWash = () => useStore(wash)

export function applyWash() {
  const w = WASHES.find((x) => x.value === wash.get()) ?? WASHES[0]
  document.documentElement.dataset.wash = w.value
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', w.bar)
}

/** Перекрашивает экран. at — откуда растекается новая краска. */
export async function dye(next: Wash, at: { x: number; y: number }) {
  if (next === wash.get()) return
  try {
    localStorage.setItem(KEY, next)
  } catch {
    /* приватный режим: ткань проживёт до закрытия вкладки */
  }
  const root = document.documentElement
  root.style.setProperty('--dye-x', `${at.x}px`)
  root.style.setProperty('--dye-y', `${at.y}px`)
  root.dataset.dyeing = ''
  root.dataset.morph = '' // красится всё сразу, отдельных предметов в этом переходе нет
  await transition(() => {
    wash.set(next)
    applyWash()
  })
  delete root.dataset.dyeing
  delete root.dataset.morph
}
