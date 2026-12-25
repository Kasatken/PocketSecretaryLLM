import { useCallback, useEffect, useRef, type PointerEvent, type RefObject } from 'react'
import { atMinute, clockOf, dayKey, minutesOf, snap } from '../../lib/dates'
import { flyFrom } from '../../motion/flip'
import { moveEvent } from './actions'
import { isGhost, minutesLong, type CalEvent } from './event'

/** Высота часа в сетке, px. Меняется вместе с --hour в Grid.module.css. */
export const HOUR_PX = 52
const STEP = 15
const DAY_MIN = 24 * 60
const LONG_PRESS = 320

type Mode = 'move' | 'resize'
type Drag = {
  mode: Mode
  event: CalEvent
  el: HTMLElement
  pointer: number
  touch: boolean
  startX: number
  startY: number
  scroll0: number
  active: boolean
  day: number
  /** Куда встанет дело, если отпустить сейчас. */
  target: { column: number; from: number; to: number }
  /** Где дело стояло: отпустили там же — менять нечего. */
  origin: { from: number; to: number }
  timer: number
}

/**
 * Перетаскивание дел по сетке. Предмет движется за указателем один к одному напрямую через transform —
 * React в этом не участвует и не может притормозить. Рядом показано место, куда дело встанет.
 *
 * Пальцем — сначала подержать: иначе прокрутка и перенос спорили бы за одно движение.
 */
export function useGridDrag(body: RefObject<HTMLDivElement>, scroller: RefObject<HTMLDivElement>, days: Date[]) {
  const drag = useRef<Drag | null>(null)
  // Столбцы запоминают свои обработчики, поэтому дни читаем в момент события, а не из замыкания.
  const shown = useRef(days)
  shown.current = days
  const hint = useRef<HTMLDivElement>(null)
  const raf = useRef(0)
  const last = useRef({ x: 0, y: 0 })
  /** Нажатие, выросшее в перенос, не должно открыть окно дела. */
  const suppressClick = useRef(false)

  const showHint = (d: Drag | null) => {
    const el = hint.current
    if (!el) return
    if (!d) {
      el.hidden = true
      return
    }
    const { column, from, to } = d.target
    el.hidden = false
    el.style.setProperty('--col', String(column))
    el.style.top = `${(from / 60) * HOUR_PX}px`
    el.style.height = `${((Math.min(to, DAY_MIN) - from) / 60) * HOUR_PX}px`
    el.textContent = `${clockOf(from)}–${clockOf(to % DAY_MIN)}`
  }

  const update = useCallback(() => {
    const d = drag.current
    const grid = body.current
    const view = scroller.current
    if (!d || !grid || !view) return
    const { x, y } = last.current
    const box = view.getBoundingClientRect()
    // У края сетка сама подъезжает: можно унести дело с утра на вечер одним движением.
    const near = 48
    const push = y < box.top + near ? y - box.top - near : y > box.bottom - near ? y - box.bottom + near : 0
    if (push) view.scrollTop += Math.max(-14, Math.min(14, push / 4))

    const dy = y - d.startY + (view.scrollTop - d.scroll0)
    const { from: from0, to: to0 } = d.origin
    const length = to0 - from0
    // Шаг — у сдвига, а не у времени: дело в 10:05 переезжает на 11:05, а не прыгает на 11:00.
    const shift = snap((dy / HOUR_PX) * 60)
    const columns = shown.current.length
    const columnWidth = grid.clientWidth / columns
    if (d.mode === 'move') {
      const dx = x - d.startX
      d.el.style.transform = `translate(${dx}px, ${dy}px)`
      const column = Math.min(columns - 1, Math.max(0, Math.round(d.day + dx / columnWidth)))
      // Конец может уйти за полночь: это законное дело, прижимать его к границе дня нельзя.
      const from = Math.min(DAY_MIN - STEP, Math.max(0, from0 + shift))
      d.target = { column, from, to: from + length }
    } else {
      const to = Math.min(DAY_MIN, Math.max(from0 + STEP, to0 + shift))
      d.el.style.height = `${Math.max(12, (length / 60) * HOUR_PX + dy)}px`
      d.target = { column: d.day, from: from0, to }
    }
    showHint(d)
    raf.current = push ? requestAnimationFrame(update) : 0
  }, [body, scroller])

  const begin = (d: Drag) => {
    d.active = true
    suppressClick.current = true
    d.el.dataset.dragging = d.mode
    document.body.style.cursor = d.mode === 'move' ? 'grabbing' : 'ns-resize'
    if (d.touch) navigator.vibrate?.(8)
    update()
  }

  /** held — указатель ещё нажат (отменили клавишей): нажатие не закончится, пока его не отпустят. */
  const finish = (commit: boolean, held = false) => {
    const d = drag.current
    drag.current = null
    cancelAnimationFrame(raf.current)
    raf.current = 0
    if (!d) return
    window.clearTimeout(d.timer)
    document.body.style.removeProperty('cursor')
    showHint(null)
    if (!d.active) return
    const from = d.el.getBoundingClientRect()
    d.el.style.removeProperty('transform')
    if (d.mode === 'resize') d.el.style.height = `${Math.max(((d.origin.to - d.origin.from) / 60) * HOUR_PX - 2, 17)}px`
    delete d.el.dataset.dragging
    const release = () => window.setTimeout(() => (suppressClick.current = false), 0)
    if (held) window.addEventListener('pointerup', release, { once: true })
    else release()

    if (commit && (d.target.column !== d.day || d.target.from !== d.origin.from || d.target.to !== d.origin.to)) {
      const day = shown.current[d.target.column]
      const start = atMinute(day, d.target.from)
      void moveEvent(d.event, start, atMinute(day, d.target.to))
    }
    // Отпустили — дело доезжает до своего места оттуда, где его оставили.
    if (d.mode === 'move')
      requestAnimationFrame(() => {
        const el = body.current?.querySelector<HTMLElement>(`[data-event="${CSS.escape(d.event.id)}"]`)
        if (el) void flyFrom(el, from)
      })
  }

  // Во время переноса пальцем страница не должна прокручиваться; отменить прокрутку можно только «неленивым» слушателем.
  useEffect(() => {
    const view = scroller.current
    if (!view) return
    const block = (e: TouchEvent) => {
      if (drag.current?.active) e.preventDefault()
    }
    const cancel = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && drag.current?.active) finish(false, true)
    }
    view.addEventListener('touchmove', block, { passive: false })
    window.addEventListener('keydown', cancel)
    return () => {
      view.removeEventListener('touchmove', block)
      window.removeEventListener('keydown', cancel)
    }
  })

  const handlers = (event: CalEvent, column: number) => ({
    onPointerDown: (e: PointerEvent<HTMLElement>) => {
      if (drag.current) {
        if (!e.isPrimary) return // второй палец переносу не мешает
        finish(false) // прошлый перенос остался без отпускания: блок исчез из-под указателя
      }
      // Хвост вчерашнего дела не тянем: у него нет ни начала, ни своей высоты.
      if (e.button !== 0 || isGhost(event) || event.allDay || dayKey(event.start) !== dayKey(shown.current[column])) return
      const el = e.currentTarget
      const mode: Mode = (e.target as HTMLElement).dataset.handle ? 'resize' : 'move'
      const touch = e.pointerType === 'touch'
      el.setPointerCapture(e.pointerId)
      last.current = { x: e.clientX, y: e.clientY }
      const from = minutesOf(event.start)
      const origin = { from, to: from + Math.max(minutesLong(event), STEP) }
      const d: Drag = {
        mode, event, el, pointer: e.pointerId, touch, startX: e.clientX, startY: e.clientY,
        scroll0: scroller.current?.scrollTop ?? 0, active: false, day: column,
        target: { column, ...origin }, origin, timer: 0,
      }
      drag.current = d
      if (touch) d.timer = window.setTimeout(() => begin(d), LONG_PRESS)
    },
    onPointerMove: (e: PointerEvent<HTMLElement>) => {
      const d = drag.current
      if (!d || e.pointerId !== d.pointer) return
      if (!d.touch && !(e.buttons & 1)) return finish(false) // кнопку отпустили за пределами окна
      last.current = { x: e.clientX, y: e.clientY }
      const far = Math.hypot(e.clientX - d.startX, e.clientY - d.startY)
      if (!d.active) {
        if (d.touch && far > 10) finish(false) // это прокрутка
        else if (!d.touch && far > 4) begin(d)
        return
      }
      if (!raf.current) update()
    },
    onPointerUp: (e: PointerEvent<HTMLElement>) => {
      if (e.pointerId === drag.current?.pointer) finish(true)
    },
    onPointerCancel: (e: PointerEvent<HTMLElement>) => {
      if (e.pointerId === drag.current?.pointer) finish(false)
    },
  })

  return { handlers, hint, suppressClick }
}

/** Минута дня под указателем и номер столбца. */
export function pointToSlot(body: HTMLElement, x: number, y: number, days: number): { column: number; minute: number } {
  const r = body.getBoundingClientRect()
  return {
    column: Math.min(days - 1, Math.max(0, Math.floor(((x - r.left) / r.width) * days))),
    minute: Math.min(DAY_MIN - STEP, Math.max(0, Math.floor((((y - r.top) / HOUR_PX) * 60) / STEP) * STEP)),
  }
}
