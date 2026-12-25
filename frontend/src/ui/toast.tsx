import { X } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { useFlip } from '../motion/flip'
import { createStore, useStore } from '../lib/store'
import { cx } from './index'
import s from './toast.module.css'

type Toast = {
  id: number
  text: string
  tone: 'plain' | 'error'
  action?: { label: string; run: () => void }
  ttl: number
  /** Перевести фокус на кнопку действия. */
  focus?: boolean
  /** Сработает, если человек не воспользовался действием: например, теперь можно удалять по-настоящему. */
  onExpire?: () => void
}

const toasts = createStore<Toast[]>([])
let nextId = 1

export function toast(text: string, options: Partial<Omit<Toast, 'id' | 'text'>> = {}): () => void {
  const id = nextId++
  const item: Toast = { id, text, tone: 'plain', ttl: options.tone === 'error' ? 7000 : 4500, ...options }
  // Больше трёх сразу никто не прочитает: самый старый завершается досрочно.
  const extra = toasts.get().slice(0, -2)
  for (const t of extra) close(t.id, true)
  toasts.set((list) => [...list, item])
  return () => close(id, false)
}

export const toastError = (text: string) => toast(text, { tone: 'error' })

function close(id: number, expired: boolean) {
  const item = toasts.get().find((t) => t.id === id)
  if (!item) return
  toasts.set((list) => list.filter((t) => t.id !== id))
  if (expired) item.onExpire?.()
}

/** Уведомления выходят из-за верхней кромки кармана. */
export function Toasts() {
  const list = useStore(toasts)
  const ref = useRef<HTMLDivElement>(null)
  useFlip(ref, list.map((t) => t.id).join())
  return (
    <div ref={ref} className={s.stack} role="region" aria-label="Уведомления">
      {list.map((t) => (
        <ToastCard key={t.id} toast={t} />
      ))}
    </div>
  )
}

function ToastCard({ toast: t }: { toast: Toast }) {
  const left = useRef(t.ttl)
  const started = useRef(0)
  const timer = useRef(0)

  const resume = () => {
    window.clearTimeout(timer.current)
    started.current = performance.now()
    timer.current = window.setTimeout(() => close(t.id, true), left.current)
  }
  // Пока на уведомление смотрят или тянутся к кнопке, время стоит.
  const pause = () => {
    window.clearTimeout(timer.current)
    left.current = Math.max(1500, left.current - (performance.now() - started.current))
  }
  const button = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    resume()
    // Чуть позже: закрывающееся окно ещё вернёт фокус туда, откуда его открыли.
    const f = t.focus ? window.setTimeout(() => button.current?.focus(), 320) : 0
    return () => {
      window.clearTimeout(timer.current)
      window.clearTimeout(f)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div
      className={cx(s.toast, t.tone === 'error' && s.error)}
      data-flip={t.id}
      data-flip-enter="none"
      role={t.tone === 'error' ? 'alert' : 'status'}
      onPointerEnter={pause}
      onPointerLeave={resume}
      onFocus={pause}
      onBlur={resume}
    >
      <span className={s.text}>{t.text}</span>
      {t.action ? (
        <button
          ref={button}
          type="button"
          className={s.action}
          onClick={() => {
            close(t.id, false)
            t.action!.run()
          }}
        >
          {t.action.label}
        </button>
      ) : null}
      <button type="button" className={s.close} aria-label="Скрыть" onClick={() => close(t.id, true)}>
        <X size={16} aria-hidden />
      </button>
    </div>
  )
}
