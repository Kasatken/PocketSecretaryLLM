import { ChevronDown } from 'lucide-react'
import { useRef, useState } from 'react'
import { addDays, atMinute, clock, dayKey, minutesOf, plural } from '../../lib/dates'
import { useFlip } from '../../motion/flip'
import { Button, IconButton } from '../../ui'
import { X } from 'lucide-react'
import { moveEvent, removeEvent, setDone } from '../calendar/actions'
import { isGhost, type CalEvent } from '../calendar/event'
import { useDay } from '../calendar/store'
import type { Row } from './timeline'
import s from './Leftovers.module.css'

/** Вчерашнее без отметки. Тихая строка вместо окна поверх всего: разобрать можно, когда удобно. */
export function Leftovers({ today, free }: { today: Date; free: Row | undefined }) {
  const yesterday = useDay(dayKey(addDays(today, -1)))
  const [open, setOpen] = useState(false)
  const storageKey = `leftovers-hidden:${dayKey(today)}`
  const [hidden, setHidden] = useState(() => localStorage.getItem(storageKey) === '1')
  const list = useRef<HTMLUListElement>(null)
  const items = yesterday.filter((e) => !e.done && !e.allDay && !e.isBreak && !isGhost(e))
  useFlip(list, items.map((e) => e.id).join())
  if (hidden || !items.length) return null

  const slot = free?.kind === 'gap' ? free : null
  // В сегодняшнее окно, если дело туда влезает; иначе завтра в то же время.
  const target = (e: CalEvent) => {
    const long = e.end.getTime() - e.start.getTime()
    const fits = slot && slot.to.getTime() - slot.from.getTime() >= long
    const start = fits ? slot.from : atMinute(addDays(today, 1), minutesOf(e.start))
    return { start, end: new Date(start.getTime() + long), label: fits ? `Сегодня в ${clock(start)}` : `Завтра в ${clock(start)}` }
  }

  return (
    <section className={s.box} aria-label="Вчерашние дела">
      <div className={s.line}>
        <button type="button" className={s.toggle} aria-expanded={open} onClick={() => setOpen((v) => !v)}>
          Вчера не отмечено: {plural(items.length, 'дело', 'дела', 'дел')}
          <ChevronDown size={16} aria-hidden />
        </button>
        <IconButton
          label="Скрыть до завтра"
          onClick={() => {
            localStorage.setItem(storageKey, '1')
            setHidden(true)
          }}
        >
          <X size={16} aria-hidden />
        </IconButton>
      </div>
      {open ? (
        <ul ref={list} className={s.list}>
          {items.map((e) => {
            const t = target(e)
            return (
              <li key={e.id} data-flip={e.id}>
                <span className={s.title}>
                  {e.title} <time>{clock(e.start)}</time>
                </span>
                <span className={s.actions}>
                  <Button
                    look="quiet"
                    onClick={(ev) => {
                      const r = ev.currentTarget.getBoundingClientRect()
                      void setDone(e, true, { x: r.left + r.width / 2, y: r.top })
                    }}
                  >
                    Сделано
                  </Button>
                  <Button look="quiet" onClick={() => void moveEvent(e, t.start, t.end)}>
                    {t.label}
                  </Button>
                  <Button look="danger" onClick={() => removeEvent(e)}>
                    Убрать
                  </Button>
                </span>
              </li>
            )
          })}
        </ul>
      ) : null}
    </section>
  )
}
