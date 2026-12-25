import { useLocation } from 'react-router-dom'
import { AppLink } from '../../app/nav'
import { formatClock, usePomodoro } from './pomodoro'
import s from './Focus.module.css'

/** Таймер в шапке — на экранах, где большого таймера не видно. */
export function FocusPill() {
  const t = usePomodoro()
  const { pathname } = useLocation()
  if (pathname === '/app' || (!t.running && !t.awaitingConfirmation)) return null
  return (
    <AppLink to="/app" className={s.pill} aria-label="Таймер фокуса: открыть">
      <span className={s.pillDot} data-rest={t.phase !== 'work' || undefined} aria-hidden />
      {t.awaitingConfirmation ? 'Фокус' : formatClock(t.remaining)}
    </AppLink>
  )
}
