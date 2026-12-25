import { createStore } from '../../lib/store'
import type { User } from '../session/session'

/** Короткая радость за сделанное: «+25» над отмеченным делом, при новом уровне — отдельное поздравление. */
export type Burst = { key: number; xp: number; level: number | null; at: { x: number; y: number } | null }

export const burst = createStore<Burst | null>(null)
let timer = 0

export function celebrate(before: User | null, after: User, at: Burst['at']) {
  const xp = XP_PER_TASK // не разница «после − до»: ответы на два быстрых нажатия дали бы «+25» и «+50»
  const level = before && after.level > before.level ? after.level : null
  burst.set({ key: Date.now(), xp, level, at })
  window.clearTimeout(timer)
  timer = window.setTimeout(() => burst.set(null), level ? 2800 : 1300)
  navigator.vibrate?.(level ? [12, 60, 18] : 10)
}

const XP_PER_LEVEL = 100
const XP_PER_TASK = 25

/** Доля пути до следующего уровня, 0…1. */
export const levelShare = (xp: number) => (xp % XP_PER_LEVEL) / XP_PER_LEVEL
export const xpToNext = (xp: number) => XP_PER_LEVEL - (xp % XP_PER_LEVEL)
