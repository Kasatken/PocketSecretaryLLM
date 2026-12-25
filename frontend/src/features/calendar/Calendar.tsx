import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { addDays, addMonths, dayKey, fromKey, longDate, monthDays, monthTitle, rangeTitle, startOfDay, weekDays } from '../../lib/dates'
import { useNow } from '../../lib/useNow'
import { PHONE, useMedia } from '../../lib/useMedia'
import { springTiming } from '../../motion/flip'
import { prefersReducedMotion } from '../../motion/spring'
import { transition } from '../../motion/viewTransition'
import { Button, IconButton, Segmented } from '../../ui'
import { Backlog } from '../backlog/Backlog'
import { Agenda } from './Agenda'
import { Grid } from './Grid'
import { Month } from './Month'
import { loadRange, prefetch, useLink, useRange } from './store'
import s from './Calendar.module.css'

type View = 'day' | 'week' | 'month'
/** На телефоне семь столбцов — это по три буквы в каждом, поэтому вместо недели там три дня. */
const views = (phone: boolean) =>
  [
    { value: 'day', label: 'День' },
    { value: 'week', label: phone ? '3 дня' : 'Неделя' },
    { value: 'month', label: 'Месяц' },
  ] as const
const KEY = 'calendar-view'

function savedView(): View {
  const v = localStorage.getItem(KEY)
  if (v === 'day' || v === 'week' || v === 'month') return v
  return window.matchMedia(PHONE).matches ? 'month' : 'week'
}

function daysOfView(view: View, d: Date, phone: boolean): Date[] {
  if (view === 'month') return monthDays(d)
  if (view === 'week') return phone ? [0, 1, 2].map((n) => addDays(startOfDay(d), n)) : weekDays(d)
  return [startOfDay(d)]
}

const step = (view: View, d: Date, n: number, phone: boolean) => (view === 'month' ? addMonths(d, n) : addDays(d, view === 'day' ? n : n * (phone ? 3 : 7)))

export default function Calendar() {
  const [params, setParams] = useSearchParams()
  const asked = params.get('day')
  const [view, setView] = useState<View>(savedView)
  const [anchor, setAnchor] = useState(() => (asked ? fromKey(asked) : startOfDay(new Date())))
  /** Куда листнули: новая неделя въезжает оттуда же. */
  const [turn, setTurn] = useState<{ n: number; dir: 0 | 1 | -1 }>({ n: 0, dir: 0 })
  const phone = useMedia(PHONE)
  const days = useMemo(() => daysOfView(view, anchor, phone), [view, anchor, phone])
  const { ready, error } = useRange(days[0], days[days.length - 1])
  const link = useLink()

  // Открыли по ссылке «Показать» из уведомления.
  useEffect(() => {
    if (!asked) return
    setAnchor(fromKey(asked))
    setParams({}, { replace: true })
  }, [asked, setParams])

  // Соседние недели и месяцы — заранее, чтобы листать без ожидания.
  useEffect(() => {
    if (!ready) return
    for (const n of [1, -1]) {
      const near = daysOfView(view, step(view, anchor, n, phone), phone)
      prefetch(near[0], near[near.length - 1])
    }
  }, [ready, view, anchor, phone])

  const go = (n: 1 | -1) => {
    setAnchor((d) => step(view, d, n, phone))
    setTurn((t) => ({ n: t.n + 1, dir: n }))
  }
  const goToday = () => {
    const today = startOfDay(new Date())
    if (dayKey(today) === dayKey(anchor)) return
    setTurn((t) => ({ n: t.n + 1, dir: today > anchor ? 1 : -1 }))
    setAnchor(today)
  }
  const show = (v: View, day = anchor) => {
    localStorage.setItem(KEY, v)
    void transition(() => {
      setTurn((t) => ({ ...t, dir: 0 }))
      setAnchor(day)
      setView(v)
    })
  }

  // Стрелки листают, когда человек не печатает и не в окне.
  const keys = useRef({ go, goToday })
  keys.current = { go, goToday }
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || (e.target as HTMLElement).closest?.('input, textarea, select, dialog, [role="radiogroup"]')) return
      if (e.key === 'ArrowLeft') keys.current.go(-1)
      else if (e.key === 'ArrowRight') keys.current.go(1)
      else if (e.code === 'KeyT') keys.current.goToday()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const stage = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (!turn.dir || prefersReducedMotion()) return
    stage.current?.animate([{ opacity: 0, transform: `translateX(${28 * turn.dir}px)` }, { opacity: 1, transform: 'none' }], springTiming('quick'))
  }, [turn])

  const swipe = useSwipe(go)
  const title = view === 'day' ? longDate(anchor) : view === 'week' ? rangeTitle(days[0], days[days.length - 1]) : monthTitle(anchor)
  const today = dayKey(useNow())
  const visible = days.some((d) => dayKey(d) === today)

  return (
    <div className={s.page} data-view={view}>
      <div className={s.main}>
        <header className={s.bar}>
          <h1>{title}</h1>
          <div className={s.nav}>
            <IconButton label="Назад" onClick={() => go(-1)}>
              <ChevronLeft size={22} aria-hidden />
            </IconButton>
            <Button look="quiet" onClick={goToday} disabled={visible && view !== 'month' && dayKey(anchor) === today}>
              Сегодня
            </Button>
            <IconButton label="Вперёд" onClick={() => go(1)}>
              <ChevronRight size={22} aria-hidden />
            </IconButton>
          </div>
          <Segmented label="Вид календаря" value={view} options={views(phone)} onChange={(v) => show(v)} />
        </header>

        {link === 'unlinked' || link === 'lost' ? (
          <p className={s.notice}>
            {link === 'lost' ? 'Google закрыл доступ к календарю.' : 'Календарь не подключён.'} <a href="/api/auth/google/start">{link === 'lost' ? 'Подключить заново' : 'Подключить'}</a>
          </p>
        ) : error ? (
          <p className={s.notice} role="alert">
            {error}{' '}
            <Button look="quiet" onClick={() => void loadRange(days[0], addDays(days[days.length - 1], 1), true)}>
              Повторить
            </Button>
          </p>
        ) : null}

        <div ref={stage} className={s.stage} data-loading={!ready || undefined} {...swipe}>
          {view === 'month' ? (
            <Month anchor={anchor} selected={dayKey(anchor)} onSelect={setAnchor} />
          ) : (
            <Grid key={view} days={days} onPickDay={(d) => show(view === 'day' ? 'week' : 'day', d)} />
          )}
        </div>
      </div>

      <aside className={s.side}>
        {view === 'month' ? <Agenda day={anchor} /> : null}
        <Backlog draggable limit={view === 'month' ? 4 : undefined} />
      </aside>
    </div>
  )
}

/** Листание пальцем: экран идёт за движением и поддаётся всё туже, а решает направление броска. */
function useSwipe(go: (n: 1 | -1) => void) {
  const start = useRef<{ x: number; y: number; t: number; locked: boolean } | null>(null)
  /** Экран возвращается туда, откуда его потянули. */
  const back = (el: HTMLElement) => {
    const from = el.style.transform
    start.current = null
    el.style.removeProperty('transform')
    el.style.removeProperty('opacity')
    if (from) el.animate([{ transform: from }, { transform: 'none' }], { duration: 260, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' })
  }
  return {
    onTouchStart: (e: React.TouchEvent<HTMLDivElement>) => {
      if (e.touches.length > 1) return back(e.currentTarget) // второй палец — это уже не листание
      const p = e.touches[0]
      start.current = { x: p.clientX, y: p.clientY, t: performance.now(), locked: false }
    },
    onTouchMove: (e: React.TouchEvent<HTMLDivElement>) => {
      const d = start.current
      if (!d || document.querySelector('[data-dragging]')) return
      const dx = e.touches[0].clientX - d.x
      const dy = e.touches[0].clientY - d.y
      if (!d.locked) {
        if (Math.abs(dy) > 10 && Math.abs(dy) > Math.abs(dx)) start.current = null
        else if (Math.abs(dx) > 12) d.locked = true
        if (!d.locked) return
      }
      e.currentTarget.style.transform = `translateX(${dx * 0.4}px)`
      e.currentTarget.style.opacity = String(1 - Math.min(0.4, Math.abs(dx) / 700))
    },
    onTouchEnd: (e: React.TouchEvent<HTMLDivElement>) => {
      const d = start.current
      start.current = null
      if (!d?.locked) return
      const el = e.currentTarget
      const dx = e.changedTouches[0].clientX - d.x
      const speed = dx / Math.max(1, performance.now() - d.t)
      if (Math.abs(dx) <= 90 && Math.abs(speed) <= 0.45) return back(el)
      el.style.removeProperty('transform')
      el.style.removeProperty('opacity')
      go(dx < 0 ? 1 : -1)
    },
    onTouchCancel: (e: React.TouchEvent<HTMLDivElement>) => back(e.currentTarget),
  }
}
