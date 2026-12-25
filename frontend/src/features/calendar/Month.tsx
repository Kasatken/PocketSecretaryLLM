import { memo, type CSSProperties, type DragEvent } from 'react'
import { clock, dayKey, longDate, monthDays, plural } from '../../lib/dates'
import { useNow } from '../../lib/useNow'
import { cx } from '../../ui'
import { IDEA_MIME } from '../backlog/Backlog'
import { ideaById, scheduleIdea } from '../backlog/store'
import { editEvent } from './EventEditor'
import { toneVar } from './event'
import { useDay } from './store'
import s from './Month.module.css'

const WEEKDAYS = ['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']
/** Сколько дел помещается в клетку: остальные видны в списке дня. */
const SHOWN = 3

export function Month({ anchor, selected, onSelect }: { anchor: Date; selected: string; onSelect: (d: Date) => void }) {
  const today = dayKey(useNow())
  const days = monthDays(anchor)

  const drop = (e: DragEvent, d: Date) => {
    const idea = ideaById(e.dataTransfer.getData(IDEA_MIME))
    delete (e.currentTarget as HTMLElement).dataset.over
    if (!idea) return
    e.preventDefault()
    void scheduleIdea(idea, dayKey(d))
  }

  return (
    <div className={s.month} style={{ '--weeks': days.length / 7 } as CSSProperties}>
      <div className={s.heads} aria-hidden>
        {WEEKDAYS.map((w) => (
          <span key={w}>{w}</span>
        ))}
      </div>
      <div className={s.cells}>
        {days.map((d) => {
          const key = dayKey(d)
          return <Cell key={key} dayKeyValue={key} time={d.getTime()} outside={d.getMonth() !== anchor.getMonth()} today={key === today} selected={key === selected} onSelect={onSelect} onDrop={drop} />
        })}
      </div>
    </div>
  )
}

const Cell = memo(
  function Cell({ dayKeyValue, time, outside, today, selected, onSelect, onDrop }: { dayKeyValue: string; time: number; outside: boolean; today: boolean; selected: boolean; onSelect: (d: Date) => void; onDrop: (e: DragEvent, d: Date) => void }) {
    const day = new Date(time)
    const events = useDay(dayKeyValue).filter((e) => !e.isBreak)
    const more = events.length - SHOWN
    return (
      <div
        className={cx(s.cell, outside && s.outside)}
        data-today={today || undefined}
        data-selected={selected || undefined}
        onClick={() => onSelect(day)}
        onDragOver={(e) => {
          if (!e.dataTransfer.types.includes(IDEA_MIME)) return
          e.preventDefault()
          e.currentTarget.dataset.over = ''
        }}
        onDragLeave={(e) => {
          delete e.currentTarget.dataset.over
        }}
        onDrop={(e) => onDrop(e, day)}
      >
        <button type="button" className={s.number} aria-pressed={selected} aria-label={`${longDate(day)}: ${events.length ? plural(events.length, 'дело', 'дела', 'дел') : 'дел нет'}`}>
          {day.getDate()}
        </button>
        <ul className={s.lines}>
          {events.slice(0, more > 0 ? SHOWN - 1 : SHOWN).map((e) => (
            <li key={e.id}>
              <button
                type="button"
                data-card
                className={cx(s.line, e.done && s.done)}
                style={{ '--tone': toneVar(e.tone) } as CSSProperties}
                data-event={dayKey(e.start) === dayKeyValue ? e.id : undefined}
                tabIndex={-1}
                onClick={(ev) => {
                  ev.stopPropagation()
                  editEvent(e.id, ev.currentTarget)
                }}
              >
                {e.allDay ? null : <time>{clock(e.start)}</time>}
                {e.title}
              </button>
            </li>
          ))}
          {more > 0 ? <li className={s.more}>и ещё {more + 1}</li> : null}
        </ul>
        <span className={s.dots} aria-hidden>
          {events.slice(0, 4).map((e) => (
            <i key={e.id} style={{ '--tone': toneVar(e.tone) } as CSSProperties} data-done={e.done || undefined} />
          ))}
        </span>
      </div>
    )
  },
  (a, b) => a.dayKeyValue === b.dayKeyValue && a.outside === b.outside && a.today === b.today && a.selected === b.selected,
)
