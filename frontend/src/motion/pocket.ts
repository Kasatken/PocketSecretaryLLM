import { prefersReducedMotion } from './spring'

/**
 * Карман — откуда всё появляется и куда уходит сделанное.
 * Движения парные: достали из-под кромки — туда же и убрали.
 */

const dock = () => document.querySelector('[data-pocket]')?.getBoundingClientRect() ?? null

/** Карточка ныряет в карман. Летит её двойник, поэтому список может сомкнуться сразу, не дожидаясь конца полёта. */
export function stash(el: HTMLElement) {
  const to = dock()
  if (!to || prefersReducedMotion()) return
  const r = el.getBoundingClientRect()
  const twin = el.cloneNode(true) as HTMLElement
  for (const node of [twin, ...twin.querySelectorAll<HTMLElement>('[data-event], [data-flip], [style*="view-transition-name"]')]) {
    node.removeAttribute('data-event')
    node.removeAttribute('data-flip')
    node.style.viewTransitionName = 'none'
  }
  twin.setAttribute('aria-hidden', 'true')
  twin.inert = true
  Object.assign(twin.style, {
    position: 'fixed', left: `${r.left}px`, top: `${r.top}px`, width: `${r.width}px`, height: `${r.height}px`, margin: '0', zIndex: '45', pointerEvents: 'none',
  })
  document.body.append(twin)
  // Чистим за собой и тогда, когда вкладку спрятали и анимация встала.
  const slot = document.querySelector('[data-pocket-slot]')?.getBoundingClientRect()
  const x = (slot ? slot.left + slot.width / 2 : to.left + to.width * 0.78) - (r.left + r.width / 2)
  const y = to.top + 28 - (r.top + r.height / 2)
  const a = twin.animate(
    [
      { transform: 'none', offset: 0, easing: 'cubic-bezier(0.3, 0, 0.4, 1)' },
      { transform: 'translateY(-14px) rotate(-1.5deg) scale(1.015)', offset: 0.24, easing: 'cubic-bezier(0.55, 0, 0.6, 1)' },
      { transform: `translate(${x}px, ${y}px) rotate(5deg) scale(0.2)`, offset: 1 },
    ],
    { duration: 620, fill: 'forwards' },
  )
  const done = () => twin.remove()
  a.finished.then(done, done)
  window.setTimeout(done, 2000)
}

/** Карточки одна за другой поднимаются из кармана и раскладываются по местам. */
export function deal(cards: HTMLElement[], step = 55) {
  const from = dock()
  if (!from || prefersReducedMotion()) return
  cards
    .filter((el) => el.getBoundingClientRect().top < window.innerHeight)
    .forEach((el, i) => {
      const r = el.getBoundingClientRect()
      const x = from.left + from.width / 2 - (r.left + r.width / 2)
      const y = from.top + 40 - r.top
      el.animate(
        [
          { transform: `translate(${x}px, ${y}px) rotate(${i % 2 ? 5 : -5}deg) scale(0.5)`, opacity: 0 },
          { opacity: 1, offset: 0.18 },
          { transform: 'none', opacity: 1 },
        ],
        { duration: 720, delay: 60 + i * step, fill: 'backwards', easing: 'cubic-bezier(0.18, 0.9, 0.24, 1)' },
      )
    })
}
