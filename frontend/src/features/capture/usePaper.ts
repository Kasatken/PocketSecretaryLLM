import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { springTiming } from '../../motion/flip'
import { prefersReducedMotion } from '../../motion/spring'

/** Листок прирастает снизу вверх: когда строк становится больше, он поднимается, а не перескакивает. */
export function useRise(ref: RefObject<HTMLElement>, signature: string) {
  const height = useRef(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const h = el.offsetHeight
    const grew = h - height.current
    height.current = h
    if (!grew || !el.dataset.up || prefersReducedMotion() || h - grew < 40) return
    el.animate([{ transform: `translateY(${grew}px)` }, { transform: 'none' }], { ...springTiming('quick'), composite: 'add' })
  }, [ref, signature])
}

/** Высота экранной клавиатуры: iPhone не сдвигает закреплённые снизу предметы сам. */
export function useKeyboardInset(on: boolean): number {
  const [inset, setInset] = useState(0)
  useEffect(() => {
    const vv = window.visualViewport
    if (!on || !vv) {
      setInset(0)
      return
    }
    const measure = () => setInset(Math.max(0, Math.round(window.innerHeight - vv.height - vv.offsetTop)))
    measure()
    vv.addEventListener('resize', measure)
    vv.addEventListener('scroll', measure)
    return () => {
      vv.removeEventListener('resize', measure)
      vv.removeEventListener('scroll', measure)
    }
  }, [on])
  return inset
}
