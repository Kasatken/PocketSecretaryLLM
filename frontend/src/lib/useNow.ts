import { useSyncExternalStore } from 'react'
import { MINUTE } from './dates'

let now = new Date()
const listeners = new Set<() => void>()
let timer = 0

function tick() {
  now = new Date()
  for (const l of [...listeners]) l()
  schedule()
}

/** Просыпаемся ровно на границе минуты, а не раз в N секунд: часы на экране не отстают и не дёргаются. */
function schedule() {
  window.clearTimeout(timer)
  if (listeners.size) timer = window.setTimeout(tick, MINUTE - (Date.now() % MINUTE) + 50)
}

const zone = () => new Intl.DateTimeFormat().resolvedOptions().timeZone
const home = zone()

function wake() {
  // Прилетели в другой пояс: все дни и часы на экране посчитаны по старому.
  if (document.visibilityState === 'visible' && zone() !== home) return window.location.reload()
  if (document.visibilityState === 'visible') tick()
}

function subscribe(l: () => void) {
  if (!listeners.size) {
    document.addEventListener('visibilitychange', wake)
    if (Date.now() - now.getTime() > MINUTE) now = new Date()
  }
  listeners.add(l)
  schedule()
  return () => {
    listeners.delete(l)
    if (!listeners.size) {
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', wake)
    }
  }
}

/** Текущее время с точностью до минуты; одно на всё приложение. */
export const useNow = () => useSyncExternalStore(subscribe, () => now)
