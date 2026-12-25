import type { CSSProperties } from 'react'
import { useLocation } from 'react-router-dom'
import { useGo } from '../../app/nav'
import { dayKey } from '../../lib/dates'
import { useNow } from '../../lib/useNow'
import { toneVar } from '../calendar/event'
import { useDay } from '../calendar/store'
import { doneShown, useDoneShown } from '../today/doneStore'
import s from './DoneTabs.module.css'

/** Больше корешков не помещается; дальше растёт только число. */
const SHOWN = 7

/** Корешки сделанных дел торчат из кармана. Нажали — карточки возвращаются в день. */
export function DoneTabs() {
  const done = useDay(dayKey(useNow())).filter((e) => e.done && !e.isBreak)
  const shown = useDoneShown()
  const go = useGo()
  const { pathname } = useLocation()
  const tabs = done.slice(-SHOWN)
  return (
    <button
      type="button"
      className={s.tabs}
      data-pocket-slot
      data-empty={!done.length || undefined}
      data-counted={pathname === '/app' || undefined}
      data-out={(shown && pathname === '/app') || undefined}
      disabled={!done.length}
      aria-label={`Сделано сегодня: ${done.length}. ${shown ? 'Убрать в карман' : 'Достать из кармана'}`}
      onClick={() => {
        if (pathname === '/app') return doneShown.set((v) => !v)
        void go('/app').then(() => doneShown.set(true))
      }}
    >
      <span className={s.count}>Сделано {done.length}</span>
      <span className={s.fan} aria-hidden>
        {tabs.map((e, i) => (
          <i key={e.id} style={{ '--tone': toneVar(e.tone), '--i': i, '--turn': `${((i * 37) % 9) - 4}deg`, '--dip': `${(i * 5) % 7}px` } as CSSProperties} />
        ))}
      </span>
    </button>
  )
}
