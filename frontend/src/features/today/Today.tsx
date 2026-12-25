import { ChevronDown, Coffee, Plus } from 'lucide-react'
import { useMemo, useRef, useState, type CSSProperties } from 'react'
import { MINUTE, addDays, atMinute, clock, dayKey, duration, longDate, minutesOf, plural, startOfDay } from '../../lib/dates'
import { useNow } from '../../lib/useNow'
import { useFlip } from '../../motion/flip'
import { sharedName } from '../../motion/viewTransition'
import { Button, Empty, Skeleton, cx } from '../../ui'
import { Advice } from '../advice/Advice'
import { Backlog } from '../backlog/Backlog'
import { moveEvent } from '../calendar/actions'
import { CheckButton } from '../calendar/CheckButton'
import { editEvent } from '../calendar/EventEditor'
import { isGhost, minutesLong, toneVar, type CalEvent } from '../calendar/event'
import { loadRange, useDay, useLink, useRange } from '../calendar/store'
import { openPocket } from '../capture/pocketStore'
import { FocusCard } from '../focus/FocusCard'
import { Leftovers } from './Leftovers'
import { buildTimeline, type Row, type Timeline } from './timeline'
import s from './Today.module.css'

/** До какого часа считаем день: дальше окна уже не предлагаем. */
const DAY_END = 22 * 60

export default function Today() {
  const now = useNow()
  const key = dayKey(now)
  const today = useMemo(() => startOfDay(now), [key]) // eslint-disable-line react-hooks/exhaustive-deps
  const { ready, error } = useRange(addDays(today, -1), addDays(today, 1))
  const link = useLink()
  const events = useDay(key)
  const t = useMemo(() => buildTimeline(events, now, atMinute(today, DAY_END)), [events, now, today])
  const missing = link === 'unlinked' || link === 'lost'

  return (
    <div className={s.page}>
      <section className={s.day} aria-labelledby="today-h">
        <header className={s.head}>
          <h1 id="today-h">{longDate(now)}</h1>
          <p className={s.summary}>{missing ? 'Календарь не подключён' : ready ? summary(t, now) : <Skeleton width="14rem" height="1.25rem" />}</p>
        </header>

        {missing ? (
          <Connect lost={link === 'lost'} />
        ) : !ready ? (
          error ? (
            <Empty title="Календарь не загрузился" action={<Button onClick={() => void loadRange(addDays(today, -1), addDays(today, 2), true)}>Повторить</Button>}>
              {error}
            </Empty>
          ) : (
            <Loading />
          )
        ) : (
          <>
            <Leftovers key={key} today={today} free={t.rows.find((r) => r.kind === 'gap')} />
            <Seam timeline={t} today={today} now={now} />
          </>
        )}
      </section>

      <aside className={s.side}>
        <FocusCard suggestion={(t.current ?? t.next)?.title} />
        {missing ? null : <Advice key={`advice-${key}`} />}
        <Backlog limit={5} />
      </aside>
    </div>
  )
}

function summary(t: Timeline, now: Date): string {
  if (t.left) {
    const first = t.current ? '' : t.next && t.next.start.getTime() - now.getTime() > 90 * MINUTE ? `, ближайшее в ${clock(t.next.start)}` : ''
    const free = t.free >= 30 ? `. Свободно ${duration(t.free)}` : ''
    return `Осталось ${plural(t.left, 'дело', 'дела', 'дел')}${first}${free}`
  }
  if (t.done.length || t.rows.some((r) => r.kind === 'event')) return 'На сегодня всё'
  return 'День свободен'
}

// ─── Шов дня ───────────────────────────────────────────────────────────────

/** Дела нанизаны на строчку: до «сейчас» она прошита, после — только намечена. */
function Seam({ timeline: t, today, now }: { timeline: Timeline; today: Date; now: Date }) {
  const [showDone, setShowDone] = useState(false)
  const list = useRef<HTMLOListElement>(null)
  const nowIndex = t.rows.findIndex((r) => r.kind === 'now')
  useFlip(list, `${showDone}|${t.done.length}|${t.rows.map(rowKey).join()}`)

  return (
    <>
      {t.allDay.length ? (
        <ul className={s.allDay} aria-label="Весь день">
          {t.allDay.map((e) => (
            <li key={e.id}>
              <button type="button" className={s.allDayItem} data-event={e.id} data-done={e.done || undefined} style={{ '--tone': toneVar(e.tone) } as CSSProperties} onClick={(ev) => editEvent(e.id, ev.currentTarget)}>
                {e.title}
              </button>
            </li>
          ))}
        </ul>
      ) : null}

      <ol ref={list} className={s.seam}>
        {t.done.length ? (
          <li className={s.doneToggle} data-flip="done-toggle" data-past>
            <button type="button" aria-expanded={showDone} onClick={() => setShowDone((v) => !v)}>
              Сделано {t.done.length}
              <ChevronDown size={16} aria-hidden />
            </button>
          </li>
        ) : null}
        {showDone ? t.done.map((e) => <EventRow key={e.id} event={e} state="done" past now={now} />) : null}
        {t.rows.map((r, i) =>
          r.kind === 'event' ? (
            <EventRow key={r.event.id} event={r.event} state={r.state} past={i < nowIndex} now={now} />
          ) : r.kind === 'gap' ? (
            <li key={rowKey(r)} className={s.gap} data-flip={rowKey(r)}>
              <time className={s.time}>{clock(r.from)}</time>
              <button
                type="button"
                className={s.gapBody}
                onClick={() => openPocket({ slot: { date: dayKey(today), time: clock(r.from), duration: r.minutes } })}
              >
                {minutesOf(r.to) === DAY_END && r.minutes >= 60 ? `Свободно до конца дня` : `Свободно ${duration(r.minutes)}`}
                <span className={s.gapAdd}>
                  <Plus size={15} strokeWidth={2.4} aria-hidden />
                  Занять
                </span>
              </button>
            </li>
          ) : (
            <li key="now" className={s.now} data-flip="now" aria-label={`Сейчас ${clock(r.at)}`}>
              <time className={s.time}>{clock(r.at)}</time>
              <span className={s.rivet} aria-hidden />
            </li>
          ),
        )}
      </ol>
      {!t.left && !t.rows.some((r) => r.kind === 'event') && !t.done.length ? (
        <p className={s.invite}>Напишите внизу, что нужно сделать, — например, «в 16 созвон с Петей». Дело само встанет на своё место.</p>
      ) : null}
    </>
  )
}

const rowKey = (r: Row) => (r.kind === 'event' ? r.event.id : r.kind === 'gap' ? `gap-${r.to.getTime()}` : 'now')

function EventRow({ event: e, state, past, now }: { event: CalEvent; state: 'done' | 'missed' | 'now' | 'next'; past: boolean; now: Date }) {
  const ghost = isGhost(e)
  const left = Math.max(1, Math.round((e.end.getTime() - now.getTime()) / MINUTE))
  const tomorrow = () => {
    const start = addDays(e.start, 1)
    void moveEvent(e, start, new Date(start.getTime() + (e.end.getTime() - e.start.getTime())))
  }
  return (
    <li
      className={cx(s.event, e.isBreak && s.pause)}
      data-flip={e.id}
      data-event={e.id}
      data-state={state}
      data-past={past || undefined}
      style={{ '--tone': toneVar(e.tone), viewTransitionName: sharedName('ev', e.id) } as CSSProperties}
    >
      <time className={s.time}>{clock(e.start)}</time>
      {e.isBreak ? (
        <span className={s.cup} aria-hidden>
          <Coffee size={14} />
        </span>
      ) : (
        <CheckButton event={e} disabled={ghost} />
      )}
      <button type="button" className={s.body} onClick={(ev) => editEvent(e.id, ev.currentTarget.closest('li'))}>
        <span className={s.title}>{e.title}</span>
        {state === 'now' ? (
          <span className={s.meta}>
            до {clock(e.end)}, ещё {duration(left)}
          </span>
        ) : state === 'missed' ? (
          <span className={s.meta}>закончилось в {clock(e.end)}, не отмечено</span>
        ) : e.space ? (
          <span className={s.meta}>
            {e.space.author}, {e.space.spaceName}
            {ghost ? ' — ещё не в календаре' : ''}
          </span>
        ) : null}
      </button>
      {state === 'missed' && !ghost ? (
        <Button look="quiet" className={s.move} onClick={tomorrow}>
          На завтра
        </Button>
      ) : (
        <span className={s.long}>{duration(minutesLong(e))}</span>
      )}
    </li>
  )
}

function Connect({ lost }: { lost: boolean }) {
  return (
    <Empty
      title={lost ? 'Google закрыл доступ к календарю' : 'Подключите календарь'}
      action={
        <a className={s.connect} href="/api/auth/google/start">
          {lost ? 'Подключить заново' : 'Подключить Google Календарь'}
        </a>
      }
    >
      {lost
        ? 'Так бывает после смены пароля или через полгода без входа. Дела на месте — нужно лишь подтвердить доступ.'
        : 'Дела живут в вашем Google Календаре: их видно на телефоне, в почте и здесь. Доступ можно отозвать в любой момент.'}
    </Empty>
  )
}

function Loading() {
  return (
    <div className={s.loading} aria-label="Календарь загружается">
      {[70, 45, 60, 52].map((w) => (
        <Skeleton key={w} width={`${w}%`} height="1.5rem" />
      ))}
    </div>
  )
}
