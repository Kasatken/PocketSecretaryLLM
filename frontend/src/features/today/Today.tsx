import { Plus } from 'lucide-react'
import { useEffect, useId, useLayoutEffect, useMemo, useRef, type CSSProperties } from 'react'
import { MINUTE, addDays, atMinute, capitalize, clock, dayKey, dayMonth, duration, minutesOf, plural, startOfDay, weekday } from '../../lib/dates'
import { useNow } from '../../lib/useNow'
import { useFlip } from '../../motion/flip'
import { deal, stash } from '../../motion/pocket'
import { flyingCard, isMoving } from '../../motion/viewTransition'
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
import { doneShown, useDoneShown } from './doneStore'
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
          <h1 id="today-h">
            {capitalize(weekday(now))}
            <span className="visually-hidden">, </span>
            <span className={s.date}>{dayMonth(now)}</span>
          </h1>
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
            <Stack timeline={t} today={today} now={now} />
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

// ─── Стопка дня ────────────────────────────────────────────────────────────

/** Раскладываем карточки из кармана один раз за загрузку страницы: дальше они просто лежат на местах. */
let dealt = false

/** День — стопка карточек: каждая чуть перекрывает предыдущую, а свободное время — пустая прорезь, куда можно вложить дело. */
function Stack({ timeline: t, today, now }: { timeline: Timeline; today: Date; now: Date }) {
  const showDone = useDoneShown() && t.done.length > 0
  const list = useRef<HTMLOListElement>(null)
  useFlip(list, `${showDone}|${t.done.length}|${t.rows.map(rowKey).join()}`)

  useLayoutEffect(() => {
    if (dealt || !list.current) return
    dealt = true
    if (isMoving()) return // пришли с другого экрана: карточки уже летят на свои места
    deal([...list.current.querySelectorAll<HTMLElement>('[data-card]')])
  }, [])
  useLayoutEffect(() => {
    if (showDone && list.current) deal([...list.current.querySelectorAll<HTMLElement>('[data-state="done"]')].reverse(), 40)
  }, [showDone])
  useEffect(() => () => doneShown.set(false), [])

  return (
    <>
      {t.allDay.length ? (
        <ul className={s.allDay} aria-label="Весь день">
          {t.allDay.map((e) => (
            <li key={e.id}>
              <button type="button" data-card className={s.allDayItem} data-event={e.id} data-done={e.done || undefined} style={{ '--tone': toneVar(e.tone) } as CSSProperties} onClick={(ev) => editEvent(e.id, ev.currentTarget)}>
                {e.title}
              </button>
            </li>
          ))}
        </ul>
      ) : null}

      <ol ref={list} className={s.stack}>
        {showDone ? t.done.map((e) => <EventCard key={e.id} event={e} state="done" now={now} />) : null}
        {t.rows.map((r) =>
          r.kind === 'event' ? (
            <EventCard key={r.event.id} event={r.event} state={r.state} now={now} />
          ) : r.kind === 'gap' ? (
            <li key={rowKey(r)} className={s.gap} data-flip={rowKey(r)}>
              <button type="button" onClick={() => openPocket({ slot: { date: dayKey(today), time: clock(r.from), duration: r.minutes } })}>
                <time className={s.time}>{clock(r.from)}</time>
                {minutesOf(r.to) === DAY_END && r.minutes >= 60 ? `Свободно до конца дня` : `Свободно ${duration(r.minutes)}`}
                <span className={s.gapAdd}>
                  <Plus size={17} strokeWidth={3} aria-hidden />
                  Занять
                </span>
              </button>
            </li>
          ) : (
            <li key="now" className={s.now} data-flip="now" aria-label={`Сейчас ${clock(r.at)}`}>
              <time>{clock(r.at)}</time>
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

/** Длинное дело занимает больше места — но не настолько, чтобы вытеснить остальные. */
const cardHeight = (minutes: number) => Math.round(Math.min(168, 62 + minutes * 0.62))

function EventCard({ event: e, state, now }: { event: CalEvent; state: 'done' | 'missed' | 'now' | 'next'; now: Date }) {
  const card = useRef<HTMLLIElement>(null)
  const ghost = isGhost(e)
  const left = Math.max(1, Math.round((e.end.getTime() - now.getTime()) / MINUTE))
  const tomorrow = () => {
    const start = addDays(e.start, 1)
    void moveEvent(e, start, new Date(start.getTime() + (e.end.getTime() - e.start.getTime())))
  }
  const meta =
    state === 'now'
      ? `до ${clock(e.end)}, ещё ${duration(left)}`
      : state === 'missed'
        ? `закончилось в ${clock(e.end)}, не отмечено`
        : `${duration(minutesLong(e))}${e.space ? `, ${e.space.author}, ${e.space.spaceName}` : ''}${ghost ? ' — ещё не в календаре' : ''}`
  return (
    <li
      ref={card}
      className={cx(s.card, e.isBreak && s.pause, ghost && s.ghost)}
      data-card={state === 'missed' ? 'full' : ''} // кнопка «На завтра» есть только у пропущенных
      data-flip={e.id}
      data-flip-enter="none"
      data-event={e.id}
      data-state={state}
      style={{ '--tone': toneVar(e.tone), '--h': `${cardHeight(minutesLong(e))}px`, ...(e.isBreak ? null : flyingCard(e.id)) } as CSSProperties}
    >
      {state === 'now' ? <Seam share={(now.getTime() - e.start.getTime()) / (e.end.getTime() - e.start.getTime())} /> : null}
      <button type="button" className={s.body} onClick={(ev) => editEvent(e.id, ev.currentTarget.closest('li'))}>
        <time className={s.time}>{clock(e.start)}</time>
        <span className={s.what}>
          <span className={s.title}>{e.title}</span>
          <span className={s.meta}>{meta}</span>
        </span>
      </button>
      {state === 'missed' && !ghost && !e.isBreak ? (
        <Button className={s.move} onClick={tomorrow}>
          На завтра
        </Button>
      ) : null}
      {e.isBreak ? null : <CheckButton event={e} disabled={ghost} onDone={() => card.current && stash(card.current)} />}
    </li>
  )
}

/** Карточку идущего дела обходит строчка: сколько прошито — столько и прошло. */
function Seam({ share }: { share: number }) {
  const id = useId()
  const edge = { x: 6, y: 6, rx: 16, pathLength: 100, style: { width: 'calc(100% - 12px)', height: 'calc(100% - 12px)' } }
  return (
    <svg className={s.seam} aria-hidden>
      <mask id={id} maskUnits="userSpaceOnUse" x="0" y="0" width="100%" height="100%">
        <rect {...edge} stroke="#fff" strokeWidth="6" fill="none" strokeDasharray={`${Math.min(100, Math.max(0, share * 100))} 100`} />
      </mask>
      <rect {...edge} pathLength={undefined} className={s.seamHint} />
      <rect {...edge} pathLength={undefined} className={s.seamDone} mask={`url(#${id})`} />
    </svg>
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
      {[96, 120, 78, 104].map((h) => (
        <Skeleton key={h} height={`${h}px`} />
      ))}
    </div>
  )
}
