import type { KeyboardEvent } from 'react'

/** Стрелки внутри группы переключателей. pick — сразу выбирать, иначе только переводить фокус (выбор — пробелом). */
export function radioKeys(e: KeyboardEvent<HTMLElement>, pick: unknown = true) {
  const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
  if (!step) return
  const all = [...e.currentTarget.querySelectorAll<HTMLElement>('[role="radio"]')]
  const at = all.indexOf(document.activeElement as HTMLElement)
  const next = all[(Math.max(at, 0) + step + all.length) % all.length]
  if (!next) return
  e.preventDefault()
  next.focus()
  if (pick) next.click()
}
