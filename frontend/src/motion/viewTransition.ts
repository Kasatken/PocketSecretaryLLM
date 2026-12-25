import { flushSync } from 'react-dom'

type Starter = (update: () => void) => { finished: Promise<void> }

/**
 * Перестраивает экран так, чтобы общие предметы доехали до новых мест (View Transitions API).
 * Где API нет или человек просит меньше движения — просто меняет содержимое.
 */
export async function transition(update: () => void): Promise<void> {
  const start = (document as unknown as { startViewTransition?: Starter }).startViewTransition
  if (!start || document.visibilityState !== 'visible' || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    update()
    return
  }
  const before = named()
  const seen = new Set(before.filter(isVisible).map((el) => el.style.viewTransitionName))
  const muted = before.filter((el) => !isVisible(el)).map(mute)
  await start
    .call(document, () => {
      flushSync(update)
      // Едут только предметы, которые были видны и остались видны. Остальное сменяется вместе с экраном: лишние слои — лишняя работа.
      for (const el of named()) if (!seen.has(el.style.viewTransitionName) || !isVisible(el)) muted.push(mute(el))
    })
    .finished.catch(() => undefined)
  for (const restore of muted) restore()
}

/** Предметы, у которых есть имя для перехода. */
const named = () => [...document.querySelectorAll<HTMLElement>('[style*="view-transition-name"]')]

/** Предмет целиком на экране и не спрятан прокруткой своего списка: снимок перехода про обрезку не знает. */
function isVisible(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect()
  const clip = el.closest('[data-clip]')?.getBoundingClientRect()
  const top = Math.max(0, clip?.top ?? 0)
  const bottom = Math.min(window.innerHeight, clip?.bottom ?? Infinity)
  return r.height > 0 && r.bottom > top + 8 && r.top < bottom - 8 && (!clip || r.top >= top - 1)
}

function mute(el: HTMLElement): () => void {
  const name = el.style.viewTransitionName
  el.style.viewTransitionName = 'none'
  return () => {
    if (el.style.viewTransitionName === 'none') el.style.viewTransitionName = name
  }
}

/** Имя предмета для перехода. В имени допустимы не все символы, поэтому id события чистим. */
export function sharedName(kind: string, id: string): string {
  return `${kind}-${id.replace(/[^a-zA-Z0-9_-]/g, '_')}`
}
