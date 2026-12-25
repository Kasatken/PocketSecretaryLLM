import { Coffee } from 'lucide-react'
import { memo, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type DragEvent, type PointerEvent } from 'react'
import { clock, clockOf, dayKey, duration, longDate, minutesOf, weekdayShort } from '../../lib/dates'
import { useStore } from '../../lib/store'
import { useNow } from '../../lib/useNow'
import { flyingCard } from '../../motion/viewTransition'
import { cx } from '../../ui'
import { IDEA_MIME } from '../backlog/Backlog'
import { ideaById, scheduleIdea } from '../backlog/store'
import { openPocket, pocket } from '../capture/pocketStore'
import { minuteOf } from '../capture/draft'
import { editEvent } from './EventEditor'
import { columnsFor, isGhost, minutesLong, slice, toneVar, type CalEvent, type Placed } from './event'
import { eventsOn, useDay } from './store'
import { HOUR_PX, pointToSlot, useGridDrag } from './useGridDrag'
import s from './Grid.module.css'

const HOURS = Array.from({ length: 23 }, (_, i) => i + 1)

/** Сетка по часам: неделя или один день. */
export function Grid({ days, onPickDay }: { days: Date[]; onPickDay: (d: Date) => void }) {
  const now = useNow()
  const body = useRef<HTMLDivElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  const { handlers, hint, suppressClick } = useGridDrag(body, scroller, days)
  const slot = useStore(pocket, (p) => p.slot)
  const [drop, setDrop] = useState<{ column: number; minute: number } | null>(null)
  const todayColumn = days.findIndex((d) => dayKey(d) === dayKey(now))
  const slotColumn = slot ? days.findIndex((d) => dayKey(d) === slot.date) : -1

  // Открываем на рабочей части дня, а не на полуночи.
  useLayoutEffect(() => {
    const el = scroller.current
    if (!el) return
    const starts = days.flatMap((d) => eventsOn(dayKey(d)).filter((e) => !e.allDay && dayKey(e.start) === dayKey(d)).map((e) => minutesOf(e.start)))
    const first = Math.min(8 * 60, ...(starts.length ? starts : [8 * 60]))
    const minute = todayColumn >= 0 ? Math.max(first, minutesOf(new Date()) - 120) : first
    el.scrollTop = (minute / 60) * HOUR_PX - 12
    // Только при первом показе: листая недели, человек остаётся на том же часе.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // ── Новое дело: нажать на пустое место или протянуть нужный отрезок ──
  const draft = useRef<{ column: number; from: number; to: number; pointer: number } | null>(null)
  const [selection, setSelection] = useState<{ column: number; from: number; to: number } | null>(null)

  /** Чем нажали. В Safari само нажатие этого не говорит, и касание на iPhone терялось. */
  const pointerType = useRef('')

  const onDown = (e: PointerEvent<HTMLDivElement>) => {
    pointerType.current = e.pointerType
    if (e.button !== 0 || e.pointerType === 'touch' || (e.target as HTMLElement).closest('[data-block]')) return
    const p = pointToSlot(body.current!, e.clientX, e.clientY, days.length)
    e.currentTarget.setPointerCapture(e.pointerId)
    draft.current = { column: p.column, from: p.minute, to: p.minute + 15, pointer: e.pointerId }
  }
  const onMove = (e: PointerEvent<HTMLDivElement>) => {
    const d = draft.current
    if (!d || d.pointer !== e.pointerId) return
    if (!(e.buttons & 1)) {
      draft.current = null // кнопку отпустили за пределами окна
      setSelection(null)
      return
    }
    const p = pointToSlot(body.current!, e.clientX, e.clientY, days.length)
    d.to = Math.max(d.from + 15, p.minute + 15)
    if (d.to > d.from + 15) setSelection({ ...d })
  }
  const onUp = () => {
    const d = draft.current
    draft.current = null
    setSelection(null)
    if (!d) return
    const dragged = d.to > d.from + 15
    openPocket({ slot: { date: dayKey(days[d.column]), time: clockOf(d.from), duration: dragged ? d.to - d.from : undefined, exact: dragged } })
  }
  const onTap = (e: React.MouseEvent<HTMLDivElement>) => {
    if (pointerType.current !== 'touch' || (e.target as HTMLElement).closest('[data-block]')) return
    const p = pointToSlot(body.current!, e.clientX, e.clientY, days.length)
    openPocket({ slot: { date: dayKey(days[p.column]), time: clockOf(Math.floor(p.minute / 30) * 30) } })
  }

  // ── Дело без даты перетащили на час ──
  const onDragOver = (e: DragEvent) => {
    if (!e.dataTransfer.types.includes(IDEA_MIME)) return
    e.preventDefault()
    const p = pointToSlot(body.current!, e.clientX, e.clientY, days.length)
    setDrop((d) => (d?.column === p.column && d.minute === p.minute ? d : p))
  }
  const onDrop = (e: DragEvent) => {
    const idea = ideaById(e.dataTransfer.getData(IDEA_MIME))
    setDrop(null)
    if (!idea) return
    e.preventDefault()
    const p = pointToSlot(body.current!, e.clientX, e.clientY, days.length)
    void scheduleIdea(idea, dayKey(days[p.column]), clockOf(p.minute))
  }

  const marks = [
    selection && { ...selection, text: `${clockOf(selection.from)}–${clockOf(selection.to)}` },
    drop && { column: drop.column, from: drop.minute, to: drop.minute + 60, text: clockOf(drop.minute) },
    !selection && slot?.time && slotColumn >= 0 && { column: slotColumn, from: minuteOf(slot.time), to: minuteOf(slot.time) + (slot.duration ?? 60), text: 'Новое дело' },
  ].filter((m): m is { column: number; from: number; to: number; text: string } => Boolean(m))

  return (
    <div className={s.grid} style={{ '--cols': days.length, '--hour': `${HOUR_PX}px` } as CSSProperties}>
      <div className={s.heads}>
        <span aria-hidden />
        {days.map((d, i) => (
          <button key={dayKey(d)} type="button" className={s.head} data-today={i === todayColumn || undefined} data-weekend={d.getDay() % 6 === 0 || undefined} onClick={() => onPickDay(d)}>
            <span className={s.weekday}>{weekdayShort(d)}</span>
            <span className={s.date}>{d.getDate()}</span>
          </button>
        ))}
      </div>
      <AllDay days={days} />

      <div ref={scroller} className={s.scroll} tabIndex={-1} data-clip>
        <div className={s.hours} aria-hidden>
          {HOURS.map((h) => (
            <span key={h} style={{ top: h * HOUR_PX }}>
              {h}:00
            </span>
          ))}
          {todayColumn >= 0 ? (
            <span className={s.nowTime} style={{ top: (minutesOf(now) / 60) * HOUR_PX }}>
              {clock(now)}
            </span>
          ) : null}
        </div>
        <div
          ref={body}
          className={s.body}
          onPointerDown={onDown}
          onPointerMove={onMove}
          onPointerUp={onUp}
          onPointerCancel={() => {
            draft.current = null
            setSelection(null)
          }}
          onClick={onTap}
          onDragOver={onDragOver}
          onDragLeave={(e) => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDrop(null)
          }}
          onDrop={onDrop}
        >
          {days.map((d, i) => (
            <DayColumn key={dayKey(d)} day={d} column={i} today={i === todayColumn} handlers={handlers} suppressClick={suppressClick} />
          ))}
          {todayColumn >= 0 ? <span className={s.nowLine} style={{ top: (minutesOf(now) / 60) * HOUR_PX, '--col': todayColumn } as CSSProperties} aria-hidden /> : null}
          {marks.map((m) => (
            <div key={m.text + m.column} className={s.mark} style={{ '--col': m.column, top: (m.from / 60) * HOUR_PX, height: ((m.to - m.from) / 60) * HOUR_PX } as CSSProperties}>
              {m.text}
            </div>
          ))}
          <div ref={hint} className={s.mark} hidden />
        </div>
      </div>
    </div>
  )
}

type Handlers = ReturnType<typeof useGridDrag>['handlers']

/** Столбец одного дня. Перерисовывается, только когда меняются дела именно этого дня. */
const DayColumn = memo(
  function DayColumn({ day, column, today, handlers, suppressClick }: { day: Date; column: number; today: boolean; handlers: Handlers; suppressClick: { current: boolean } }) {
    const events = useDay(dayKey(day))
    const placed = useMemo(() => columnsFor(events.filter((e) => !e.allDay)), [events])
    return (
      <div className={s.column} data-today={today || undefined}>
        {placed.map((p) => (
          <Block key={p.event.id} placed={p} day={day} column={column} today={today} handlers={handlers} suppressClick={suppressClick} />
        ))}
      </div>
    )
  },
  (a, b) => a.day.getTime() === b.day.getTime() && a.column === b.column && a.today === b.today,
)

function Block({ placed, day, column, today, handlers, suppressClick }: { placed: Placed; day: Date; column: number; today: boolean; handlers: Handlers; suppressClick: { current: boolean } }) {
  const { event: e, column: lane, columns } = placed
  const { from, to } = slice(e, day)
  const height = Math.max(((to - from) / 60) * HOUR_PX - 2, 19)
  const own = dayKey(e.start) === dayKey(day)
  // Время и так видно по сетке: сначала название, а время — если осталось место
  const withTime = height >= 62 && !e.isBreak
  // Сколько целых строк названия помещается: половина строки читается хуже, чем многоточие.
  const lines = Math.max(1, Math.floor((height - 8 - (withTime ? 17 : 0)) / 17))
  const label = `${e.title}, ${clock(e.start)}–${clock(e.end)}${e.done ? ', сделано' : ''}`
  return (
    <button
      type="button"
      className={cx(s.block, e.isBreak && s.pause, e.done && s.done, isGhost(e) && s.ghost)}
      data-event={own ? e.id : undefined}
      data-block
      data-card
      data-size={height < 24 ? 'xs' : height < 44 ? 's' : 'm'}
      style={
        {
          '--tone': toneVar(e.tone),
          top: (from / 60) * HOUR_PX,
          height,
          left: `${(lane / columns) * 100}%`,
          width: `calc(${100 / columns}% - 3px)`,
          '--lines': lines,
          ...(today && own && !e.isBreak ? flyingCard(e.id, e.tone) : null),
        } as CSSProperties
      }
      aria-label={`${longDate(day)}. ${label}`}
      title={label}
      onClick={(ev) => {
        if (!suppressClick.current) editEvent(e.id, ev.currentTarget)
      }}
      {...handlers(e, column)}
    >
      {e.isBreak ? <Coffee size={12} aria-hidden /> : null}
      <span className={s.blockTitle}>{e.isBreak ? duration(minutesLong(e)) : e.title}</span>
      {withTime ? <span className={s.blockTime}>{clock(e.start)}–{clock(e.end)}</span> : null}
      {e.isBreak || isGhost(e) || !own || to >= 24 * 60 ? null : <span className={s.handle} data-handle aria-hidden />}
    </button>
  )
}

/** Дела на весь день. Если их нет ни в одном столбце, строка скрыта стилями. */
function AllDay({ days }: { days: Date[] }) {
  return (
    <div className={s.allDay}>
      <span className={s.allDayLabel}>весь день</span>
      {days.map((d) => (
        <AllDayCell key={dayKey(d)} day={d} />
      ))}
    </div>
  )
}

function AllDayCell({ day }: { day: Date }) {
  const events = useDay(dayKey(day)).filter((e) => e.allDay)
  return (
    <div>
      {events.map((e: CalEvent) => (
        <button key={e.id} type="button" data-card className={cx(s.chip, e.done && s.done)} style={{ '--tone': toneVar(e.tone) } as CSSProperties} data-event={dayKey(e.start) === dayKey(day) ? e.id : undefined} aria-label={`${longDate(day)}, весь день. ${e.title}`} title={e.title} onClick={(ev) => editEvent(e.id, ev.currentTarget)}>
          {e.title}
        </button>
      ))}
    </div>
  )
}
