/**
 * Движение, которым управляет палец: пружина считается по кадрам, поэтому её можно перехватить
 * на лету и передать ей скорость броска. Для всего остального хватает кривых --spring из tokens.css.
 */

export type SpringOptions = {
  from: number
  to: number
  /** px/с в момент отпускания */
  velocity?: number
  /** Секунды до цели «на глаз»; меньше — резче. */
  response?: number
  /** 1 — без отскока; меньше — с отскоком, уместно только после броска. */
  damping?: number
  onUpdate: (value: number) => void
  onDone?: () => void
}

export type SpringHandle = {
  /** Останавливает пружину и отдаёт её текущее положение и скорость — с них продолжит следующий жест. */
  stop: () => { value: number; velocity: number }
}

export function animateSpring(o: SpringOptions): SpringHandle {
  const response = o.response ?? 0.36
  const damping = o.damping ?? 1
  const omega = (2 * Math.PI) / response
  let x = o.from
  let v = o.velocity ?? 0
  let last = performance.now()
  let raf = 0

  const finish = () => {
    x = o.to
    v = 0
    o.onUpdate(x)
    o.onDone?.()
  }

  const frame = (now: number) => {
    // Шагаем мелко: после подвисшего кадра большая дельта «взорвала» бы пружину.
    let dt = Math.min((now - last) / 1000, 0.064)
    last = now
    while (dt > 0) {
      const step = Math.min(dt, 0.004)
      const a = -omega * omega * (x - o.to) - 2 * damping * omega * v
      v += a * step
      x += v * step
      dt -= step
    }
    if (Math.abs(x - o.to) < 0.4 && Math.abs(v) < 8) {
      finish()
      return
    }
    o.onUpdate(x)
    raf = requestAnimationFrame(frame)
  }

  if (prefersReducedMotion()) finish()
  else raf = requestAnimationFrame(frame)

  return {
    stop: () => {
      cancelAnimationFrame(raf)
      return { value: x, velocity: v }
    },
  }
}

export function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

/** Где предмет остановился бы сам: цель выбирают по этой точке, а не по месту, где отпустили палец. */
export function project(velocity: number, deceleration = 0.996): number {
  return ((velocity / 1000) * deceleration) / (1 - deceleration)
}

/** За краем предмет поддаётся всё неохотнее, а не упирается в стену. */
export function rubberband(overshoot: number, dimension: number, k = 0.55): number {
  return (overshoot * dimension * k) / (dimension + k * Math.abs(overshoot))
}

/** Скорость указателя по последним движениям (px/с). */
export class VelocityTracker {
  private points: { t: number; v: number }[] = []

  push(v: number, t = performance.now()) {
    this.points.push({ t, v })
    while (this.points.length > 2 && t - this.points[0].t > 90) this.points.shift()
  }

  get(): number {
    const a = this.points[0]
    const b = this.points[this.points.length - 1]
    if (!a || !b || b.t - a.t < 8 || performance.now() - b.t > 90) return 0
    return ((b.v - a.v) / (b.t - a.t)) * 1000
  }
}
