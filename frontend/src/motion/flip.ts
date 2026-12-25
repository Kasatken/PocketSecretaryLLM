import { useLayoutEffect, useRef, type RefObject } from 'react'
import { prefersReducedMotion } from './spring'

const css = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim()

/** Кривая и длительность пружины из токенов — одни и те же в CSS и в JS. */
export function springTiming(kind: 'spring' | 'quick' | 'lively' = 'spring'): KeyframeAnimationOptions {
  return { duration: parseFloat(css(`--t-${kind}`)) || 450, easing: css(`--${kind}`) || 'ease-out' }
}

/**
 * Список, который перестраивается плавно: элементы сами доезжают до новых мест, новые проявляются.
 * Помечайте строки атрибутом data-flip с постоянным ключом.
 *
 * Сдвиг накладывается поверх уже идущего (composite: 'add'), поэтому частые изменения не дёргаются:
 * новое движение подхватывает старое, а не начинает заново.
 */
export function useFlip<T extends HTMLElement>(ref: RefObject<T>, signature: string) {
  const places = useRef<Map<string, { x: number; y: number }> | null>(null)

  useLayoutEffect(() => {
    const root = ref.current
    if (!root) return
    const next = new Map<string, { x: number; y: number }>()
    const items = root.querySelectorAll<HTMLElement>('[data-flip]')
    for (const el of items) next.set(el.dataset.flip!, offsetWithin(el, root))
    const prev = places.current
    places.current = next
    if (!prev || prefersReducedMotion()) return

    const timing = springTiming()
    for (const el of items) {
      const key = el.dataset.flip!
      const was = prev.get(key)
      const now = next.get(key)!
      if (!was) {
        if (el.dataset.flipEnter === 'none') continue
        el.animate([{ opacity: 0, transform: 'scale(0.97)' }, { opacity: 1, transform: 'none' }], { ...springTiming('quick') })
        continue
      }
      const dx = was.x - now.x
      const dy = was.y - now.y
      if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) continue
      el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { ...timing, composite: 'add' })
    }
  }, [ref, signature])
}

/** Положение в раскладке без учёта transform — иначе незаконченное движение попало бы в расчёт дважды. */
function offsetWithin(el: HTMLElement, root: HTMLElement): { x: number; y: number } {
  let x = 0
  let y = 0
  let node: HTMLElement | null = el
  while (node && node !== root) {
    x += node.offsetLeft
    y += node.offsetTop
    node = node.offsetParent as HTMLElement | null
  }
  return { x, y }
}

/**
 * Перелёт: el появляется на своём месте, но путь начинает из прямоугольника from.
 * Так добавленное дело вылетает из кармана на строчку дня.
 */
export function flyFrom(el: HTMLElement, from: DOMRect, delay = 0): Promise<void> {
  const to = el.getBoundingClientRect()
  if (prefersReducedMotion() || to.width === 0) return Promise.resolve()
  const dx = from.left - to.left
  const dy = from.top - to.top
  const sx = Math.min(Math.max(from.width / to.width, 0.5), 1.6)
  // Анимируем только transform и opacity: их двигает видеокарта. Бумага и тень на время полёта — из [data-flying] в base.css.
  el.dataset.flying = ''
  const a = el.animate(
    [
      { transform: `translate(${dx}px, ${dy}px) scaleX(${sx})`, transformOrigin: 'left top', opacity: 0.4 },
      { opacity: 1, offset: 0.25 },
      { transform: 'none', transformOrigin: 'left top', opacity: 1 },
    ],
    { ...springTiming('lively'), duration: 640, delay, fill: 'backwards' },
  )
  const landed = () => void delete el.dataset.flying
  return a.finished.then(landed, landed)
}

/**
 * Предмет уходит с экрана и остаётся невидимым, пока его не уберут из списка (или пока движение не отменят).
 * pocket — ныряет за кромку кармана: так видно, куда делось принятое; fade — просто гаснет.
 */
export function leave(el: HTMLElement, how: 'pocket' | 'fade'): Animation {
  el.dataset.flying = ''
  const dock = how === 'pocket' ? document.querySelector('[data-pocket]')?.getBoundingClientRect() : null
  const go = (frames: Keyframe[], timing: KeyframeAnimationOptions) => {
    const a = el.animate(frames, { ...timing, fill: 'forwards' })
    a.oncancel = () => void delete el.dataset.flying // передумали: предмет остаётся на месте
    return a
  }
  if (!dock || prefersReducedMotion()) return go([{ opacity: 1 }, { opacity: 0 }], { duration: 180, easing: 'ease-out' })
  const r = el.getBoundingClientRect()
  const dx = dock.left + dock.width / 2 - (r.left + r.width / 2)
  const dy = dock.top + 40 - r.top
  return go(
    [{ transform: 'none', opacity: 1 }, { opacity: 1, offset: 0.7 }, { transform: `translate(${dx}px, ${dy}px) scale(0.35)`, opacity: 0 }],
    { duration: 520, easing: 'cubic-bezier(0.5, 0, 0.3, 1)' },
  )
}
