import { flushSync } from 'react-dom'

type Running = { finished: Promise<void>; ready: Promise<void>; skipTransition: () => void }
type Starter = (update: () => void) => Running

/**
 * Пока предметы летят, браузер не отдаёт им нажатий. Ждать анимацию человек не обязан:
 * нажатие сразу заканчивает переход и достаётся тому, что оказалось под пальцем.
 */
let current: Running | null = null

function impatient(t: Running) {
  current = t
  // Прерванный переход — не ошибка: новое состояние уже на экране.
  t.ready.catch(() => undefined)
  const over = () => {
    if (current === t) current = null
  }
  t.finished.then(over, over)
}

if (typeof window !== 'undefined') {
  let caught = false
  window.addEventListener(
    'pointerdown',
    () => {
      caught = current !== null
      current?.skipTransition()
    },
    true,
  )
  window.addEventListener(
    'click',
    (e) => {
      if (!caught || !e.isTrusted) return
      caught = false
      if (e.target !== document.body && e.target !== document.documentElement) return
      const el = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('button, a, input, textarea, select, [role="radio"]')
      if (!el) return
      e.stopPropagation()
      el.focus({ preventScroll: true })
      if (el instanceof HTMLTextAreaElement) el.setSelectionRange(el.value.length, el.value.length)
      el.click()
    },
    true,
  )
}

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
  const t = start.call(document, () => {
    flushSync(update)
    // Едут только предметы, которые были видны и остались видны. Остальное сменяется вместе с экраном: лишние слои — лишняя работа.
    for (const el of named()) if (!seen.has(el.style.viewTransitionName) || !isVisible(el)) muted.push(mute(el))
  })
  impatient(t)
  await t.finished.catch(() => undefined)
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

const canMorph = () =>
  'startViewTransition' in document && document.visibilityState === 'visible' && !window.matchMedia('(prefers-reduced-motion: reduce)').matches

/**
 * Предмет превращается в другой: карточка — в окно, окно — обратно в карточку.
 * from и to ищутся до и после update; браузер сам ведёт рамку между ними, а содержимое сменяет внахлёст.
 */
export async function morph(from: () => Element | null, update: () => void, to: () => Element | null): Promise<void> {
  if (!canMorph()) return update()
  const root = document.documentElement
  const mark = (el: Element | null) => {
    if (!el) return
    el.setAttribute('data-morph-target', '')
    const card = el.closest('[data-card]') ?? el.querySelector('[data-card]')
    if (card) root.style.setProperty('--morph-tone', getComputedStyle(card).getPropertyValue('--tone'))
  }
  const clear = () => document.querySelectorAll('[data-morph-target]').forEach((el) => el.removeAttribute('data-morph-target'))
  clear()
  root.dataset.morph = ''
  mark(from())
  const start = (document as unknown as { startViewTransition: Starter }).startViewTransition
  const t = start.call(document, () => {
    clear()
    flushSync(update)
    mark(to())
  })
  impatient(t)
  running++
  await t.finished.catch(() => undefined)
  if (--running) return // уже идёт следующее превращение: метки принадлежат ему
  clear()
  delete root.dataset.morph
}

let running = 0

/** Имя и цвет карточки дела: по ним она узнаётся на следующем экране и не теряет цвет в полёте. */
export const flyingCard = (id: string, tone: number) => ({ viewTransitionName: sharedName('ev', id), viewTransitionClass: `card tone-${tone}` })
