import { Plus } from 'lucide-react'
import { useRef, type CSSProperties } from 'react'
import { capitalize, clock, dayKey, dayMonth, duration, longDate, relativeDay } from '../../lib/dates'
import { useFlip } from '../../motion/flip'
import { Button } from '../../ui'
import { openPocket } from '../capture/pocketStore'
import { CheckButton } from './CheckButton'
import { editEvent } from './EventEditor'
import { isGhost, minutesLong, toneVar } from './event'
import { useDay } from './store'
import s from './Agenda.module.css'

/** Дела выбранного дня списком — рядом с месяцем. */
export function Agenda({ day }: { day: Date }) {
  const events = useDay(dayKey(day)).filter((e) => !e.isBreak)
  const list = useRef<HTMLUListElement>(null)
  useFlip(list, events.map((e) => e.id).join())
  const word = relativeDay(day)
  const near = ['сегодня', 'завтра', 'послезавтра', 'вчера'].includes(word)
  const title = near ? `${capitalize(word)}, ${dayMonth(day)}` : longDate(day)
  return (
    <section className={s.agenda} aria-label={title}>
      <div className={s.head}>
        <h2>{title}</h2>
        <Button look="quiet" onClick={() => openPocket({ slot: { date: dayKey(day) } })}>
          <Plus size={16} strokeWidth={2.4} aria-hidden />
          Дело
        </Button>
      </div>
      {events.length ? (
        <ul ref={list} key={dayKey(day)} className={s.list}>
          {events.map((e) => (
            <li key={e.id} data-flip={e.id} data-flip-enter="none" data-card className={s.item} data-done={e.done || undefined} style={{ '--tone': toneVar(e.tone) } as CSSProperties}>
              <CheckButton event={e} disabled={isGhost(e)} />
              <button type="button" className={s.body} onClick={(ev) => editEvent(e.id, ev.currentTarget)}>
                <span className={s.title}>{e.title}</span>
                <span className={s.meta}>{e.allDay ? 'весь день' : `${clock(e.start)}, ${duration(minutesLong(e))}`}</span>
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className={s.empty}>Дел нет</p>
      )}
    </section>
  )
}
