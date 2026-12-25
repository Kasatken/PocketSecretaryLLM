import { useEffect, useLayoutEffect, useRef, type CSSProperties, type ReactNode } from 'react'
import { useLocation, useSearchParams } from 'react-router-dom'
import { EventEditor } from '../features/calendar/EventEditor'
import { Pocket } from '../features/capture/Pocket'
import { openPocket, pocket } from '../features/capture/pocketStore'
import { FocusPill } from '../features/focus/FocusPill'
import { Burst } from '../features/progress/Burst'
import { levelShare, xpToNext } from '../features/progress/celebrate'
import { nameOf, updateProfile, useUser } from '../features/session/session'
import { usePending, usePendingPolling } from '../features/spaces/store'
import { deviceTimezone } from '../lib/dates'
import { timezoneLabel } from '../lib/timezones'
import { Avatar, cx } from '../ui'
import { ConfirmHost } from '../ui/confirm'
import { Toasts, toast, toastError } from '../ui/toast'
import { Brand } from './Brand'
import { AppLink } from './nav'
import s from './Shell.module.css'

/** Каркас приложения: шапка сверху, карман снизу, между ними — текущий экран. */
export function Shell({ children }: { children: ReactNode }) {
  const waiting = usePending().length
  usePendingPolling()
  useTimezoneHint()
  useGoogleResult()

  return (
    <div className={cx(s.shell, 'sewn-left')}>
      <header className={s.header}>
        <Brand to="/app" />
        <Nav pending={waiting} />
        <div className={s.side}>
          <FocusPill />
          <Me />
        </div>
      </header>
      <main className={cx(s.main, 'vt-screen')}>{children}</main>
      <Toasts />
      <Pocket pending={waiting} />
      <EventEditor />
      <ConfirmHost />
      <Burst />
    </div>
  )
}

const link = ({ isActive }: { isActive: boolean }) => cx(s.link, isActive && s.linkActive)

/** Активный раздел держит шлёвка — петля на поясе. При переходе она проезжает к новому. */
function Nav({ pending }: { pending: number }) {
  const ref = useRef<HTMLElement>(null)
  const { pathname } = useLocation()

  useLayoutEffect(() => {
    const nav = ref.current
    if (!nav) return
    const place = () => {
      const active = nav.querySelector<HTMLElement>(`.${s.linkActive}`)
      nav.toggleAttribute('data-worn', Boolean(active))
      if (!active) return
      nav.style.setProperty('--x', `${active.offsetLeft}px`)
      nav.style.setProperty('--w', `${active.offsetWidth}px`)
    }
    place()
    const ro = new ResizeObserver(place)
    ro.observe(nav)
    return () => ro.disconnect()
  }, [pathname, pending])

  return (
    <nav ref={ref} className={s.nav} aria-label="Разделы">
      <AppLink to="/app" className={link}>
        Сегодня
      </AppLink>
      <AppLink to="/calendar" className={link}>
        Календарь
      </AppLink>
      <AppLink to="/spaces" className={link}>
        Вместе
        {pending ? (
          <span className={s.count}>
            {pending}
            <span className="visually-hidden"> ждут ответа</span>
          </span>
        ) : null}
      </AppLink>
    </nav>
  )
}

function Me() {
  const user = useUser()
  const name = nameOf(user)
  const xp = user?.experience_points ?? 0
  return (
    <AppLink to="/profile" className={({ isActive }) => cx(s.me, isActive && s.meActive)} aria-label={`Профиль: ${name}, уровень ${user?.level ?? 1}`} title={`Уровень ${user?.level ?? 1}, до следующего ${xpToNext(xp)} XP`}>
      <svg viewBox="0 0 44 44" className={s.ring} aria-hidden style={{ '--share': levelShare(xp) } as CSSProperties}>
        <circle cx="22" cy="22" r="20" pathLength={1} />
        <circle cx="22" cy="22" r="20" pathLength={1} className={s.ringFill} />
      </svg>
      <Avatar name={name} src={user?.avatar_url} size={34} />
    </AppLink>
  )
}

/** Вернулись со страницы согласия Google: ?google=connected или ?google=error&reason=… */
function useGoogleResult() {
  const [params, setParams] = useSearchParams()
  const result = params.get('google')
  const reason = params.get('reason') ?? ''
  const told = useRef('')
  useEffect(() => {
    if (!result) {
      told.current = ''
      return
    }
    if (told.current !== result) {
      told.current = result
      if (result === 'connected') {
        toast('Календарь подключён')
        if (pocket.get().text) openPocket() // дело, ради которого подключали, ждёт в кармане
      }
      else toastError(GOOGLE_TROUBLE[reason] ?? 'Google не подключился. Попробуйте ещё раз.')
    }
    setParams({}, { replace: true })
  }, [result, reason, setParams])
}

const GOOGLE_TROUBLE: Record<string, string> = {
  access_denied: 'Вы отменили доступ в окне Google. Без него дела некуда записывать.',
  not_configured: 'Google Календарь пока не настроен на сервере.',
  bad_state: 'Вход в приложение сменился, пока было открыто окно Google. Подключите ещё раз.',
}

/** Часы на устройстве и в профиле разошлись: совет дня и отчёт считали бы сутки по чужому поясу. */
function useTimezoneHint() {
  const user = useUser()
  const saved = user?.timezone
  useEffect(() => {
    const device = deviceTimezone()
    if (!saved || !device || device === saved || sameClock(device, saved)) return
    const key = `tz-asked:${device}`
    if (localStorage.getItem(key)) return
    localStorage.setItem(key, '1')
    toast(`Часы на устройстве — ${timezoneLabel(device)}, а в профиле — ${timezoneLabel(saved)}`, {
      ttl: 14_000,
      action: { label: 'Переключить', run: () => void updateProfile({ timezone: device }) },
    })
  }, [saved])
}

function sameClock(a: string, b: string): boolean {
  const now = new Date()
  const at = (timeZone: string) => now.toLocaleString('sv-SE', { timeZone })
  try {
    return at(a) === at(b)
  } catch {
    return true
  }
}
