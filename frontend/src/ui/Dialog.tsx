import { useLayoutEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { useMedia } from '../lib/useMedia'
import { VelocityTracker, animateSpring, project, rubberband, type SpringHandle } from '../motion/spring'
import { cx } from './index'
import s from './Dialog.module.css'

export type Anchor = { left: number; top: number; right: number; bottom: number }

/** Уже этого любое окно — лист снизу. */
const SHEET = '(max-width: 640px)'
const EXIT_MS = 240

/**
 * Окно на нативном <dialog>: браузер сам держит фокус внутри, закрывает по Esc и гасит остальной экран
 * для диктора. С anchor вырастает из предмета, на который нажали; на телефоне всегда лист снизу.
 */
export function Dialog({
  open,
  onClose,
  label,
  anchor,
  morphs = false,
  children,
}: {
  open: boolean
  onClose: (how?: 'escape') => void
  label: string
  anchor?: Anchor | null
  /** Окно раскрывается из карточки (motion/viewTransition → morph): своё появление и уход ему не нужны. */
  morphs?: boolean
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const [mounted, setMounted] = useState(open)
  const phone = useMedia(SHEET)
  if (open && !mounted) setMounted(true)

  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    if (open) {
      if (!el.open) {
        el.showModal()
        // По умолчанию фокус на самом окне. Поле с data-autofocus получает его сразу — но не на телефоне, где выскочит клавиатура.
        const field = phone ? null : el.querySelector<HTMLElement>('[data-autofocus]')
        ;(field ?? el).focus({ preventScroll: true })
      }
      if (anchor && !phone) (morphs ? placeOver : placeNear)(el, anchor)
      else el.style.removeProperty('left'), el.style.removeProperty('top')
      void el.offsetHeight // браузер должен увидеть начальное положение, иначе появления не будет
      el.dataset.state = 'open'
      return
    }
    el.dataset.state = 'closed'
    if (morphs) {
      if (el.open) el.close()
      setMounted(false)
      return
    }
    const t = window.setTimeout(() => {
      el.close()
      setMounted(false)
    }, EXIT_MS)
    return () => window.clearTimeout(t)
  }, [open, mounted, anchor, phone, morphs])

  const drag = useDismissDrag(ref, onClose)
  const pressedOutside = useRef(false)
  if (!mounted) return null

  return (
    <dialog
      ref={ref}
      className={cx(s.dialog, phone ? s.sheet : anchor ? s.popover : s.center)}
      data-state="closed"
      data-morphs={morphs || undefined}
      tabIndex={-1}
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault()
        onClose('escape')
      }}
      // Закрываем по отпусканию: иначе то же касание дотянется до дела под окном.
      onPointerDown={(e) => {
        pressedOutside.current = e.target === ref.current && isOutside(e, ref.current)
      }}
      onClick={(e) => {
        if (pressedOutside.current && e.target === ref.current) onClose()
        pressedOutside.current = false
      }}
    >
      <div className={s.grip} aria-hidden {...drag} />
      <div className={s.body} data-paper>
        {children}
      </div>
    </dialog>
  )
}

function isOutside(e: PointerEvent, el: HTMLElement): boolean {
  const r = el.getBoundingClientRect()
  return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom
}

/** Ставит окно туда, где лежала карточка: она раскрывается на своём месте. */
function placeOver(el: HTMLDialogElement, a: Anchor) {
  const edge = 16
  const { offsetWidth: w, offsetHeight: h } = el
  const within = (v: number, size: number, room: number) => Math.min(Math.max(v, edge), room - size - edge)
  el.style.left = `${within((a.left + a.right - w) / 2, w, window.innerWidth)}px`
  el.style.top = `${within((a.top + a.bottom - h) / 2, h, window.innerHeight)}px`
}

/** Ставит окно сбоку от предмета, а если не влезает — под или над ним. Точка роста смотрит на предмет. */
function placeNear(el: HTMLDialogElement, a: Anchor) {
  const gap = 10
  const edge = 12
  const { offsetWidth: w, offsetHeight: h } = el
  const vw = window.innerWidth
  const vh = window.innerHeight
  let left: number
  let top = Math.min(Math.max(a.top - 8, edge), vh - h - edge)
  if (a.right + gap + w + edge <= vw) left = a.right + gap
  else if (a.left - gap - w >= edge) left = a.left - gap - w
  else {
    left = Math.min(Math.max((a.left + a.right - w) / 2, edge), vw - w - edge)
    top = a.bottom + gap + h + edge <= vh ? a.bottom + gap : Math.max(edge, a.top - gap - h)
  }
  el.style.left = `${left}px`
  el.style.top = `${top}px`
  const ox = Math.min(Math.max((a.left + a.right) / 2 - left, 0), w)
  const oy = Math.min(Math.max((a.top + a.bottom) / 2 - top, 0), h)
  el.style.transformOrigin = `${ox}px ${oy}px`
}

/** Лист едет за пальцем один к одному и закрывается, если бросок направлен вниз. */
function useDismissDrag(ref: React.RefObject<HTMLDialogElement>, onClose: () => void) {
  const pointer = useRef(-1)
  const state = useRef<{ startY: number; y: number; velocity: VelocityTracker } | null>(null)
  const spring = useRef<SpringHandle | null>(null)

  const move = (y: number) => {
    const el = ref.current
    if (el) el.style.transform = `translateY(${y}px)`
  }
  return {
    onPointerDown: (e: PointerEvent<HTMLElement>) => {
      if (state.current && !e.isPrimary) return // второй палец
      pointer.current = e.pointerId
      const from = spring.current?.stop().value ?? 0
      spring.current = null
      e.currentTarget.setPointerCapture(e.pointerId)
      ref.current?.setAttribute('data-dragging', '')
      state.current = { startY: e.clientY - from, y: from, velocity: new VelocityTracker() }
    },
    onPointerMove: (e: PointerEvent<HTMLElement>) => {
      const d = state.current
      if (!d || e.pointerId !== pointer.current) return
      const raw = e.clientY - d.startY
      d.y = raw < 0 ? rubberband(raw, 240) : raw
      d.velocity.push(e.clientY)
      move(d.y)
    },
    onPointerUp: (e: PointerEvent<HTMLElement>) => release(e.pointerId, true),
    onPointerCancel: (e: PointerEvent<HTMLElement>) => release(e.pointerId, false),
  }

  /** thrown = false — систему перебила другая рука или звонок: лист просто возвращается. */
  function release(id: number, thrown: boolean) {
    const d = state.current
    const el = ref.current
    if (id !== pointer.current) return
    state.current = null
    if (!d || !el) return
    const v = thrown ? d.velocity.get() : 0
    const dismiss = thrown && v >= -50 && d.y + project(v) > el.offsetHeight * 0.45
    spring.current = animateSpring({
      from: d.y,
      to: dismiss ? el.offsetHeight + 24 : 0,
      velocity: v,
      response: 0.3,
      damping: dismiss ? 1 : 0.85,
      onUpdate: move,
      onDone: () => {
        spring.current = null
        el.removeAttribute('data-dragging')
        if (dismiss) onClose()
        else el.style.removeProperty('transform')
      },
    })
  }
}
