import { Suspense, useEffect, useRef, type ReactNode } from 'react'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { restore, useSession, wasSignedIn } from '../features/session/session'
import { Button, Empty } from '../ui'
import { googleReturn, pathAfterLogin } from '../features/session/googleLogin'
import { toast } from '../ui/toast'
import { ErrorBoundary } from './ErrorBoundary'
import { useGo } from './nav'
import { Shell } from './Shell'
import { Auth, Calendar, Landing, PersonalData, Privacy, Profile, Space, Spaces, Today, preload } from './screens'

export function App() {
  return (
    <ErrorBoundary>
      <BrowserRouter basename={import.meta.env.BASE_URL}>
        <Suspense fallback={null}>
          <Routes>
            <Route path="/" element={<Guest><Landing /></Guest>} />
            <Route path="/login" element={<Guest><Auth /></Guest>} />
            <Route path="/privacy" element={<Privacy />} />
            <Route path="/personal-data" element={<PersonalData />} />
            <Route path="/app/calendar" element={<Navigate to="/calendar" replace />} />
            <Route path="/app/profile" element={<Navigate to="/profile" replace />} />
            <Route element={<Private />}>
              <Route path="/app" element={<Today />} />
              <Route path="/calendar" element={<Calendar />} />
              <Route path="/spaces" element={<Spaces />} />
              <Route path="/spaces/:id" element={<Space />} />
              <Route path="/profile" element={<Profile />} />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
    </ErrorBoundary>
  )
}

/** Экраны приложения. Гостя отправляем на вход, запомнив адрес: ссылка-приглашение не должна потеряться. */
function Private() {
  const { status } = useSession()
  const { pathname, search, hash } = useLocation()

  // Соседние экраны подгружаем, когда текущий уже показан.
  useEffect(() => {
    if (status !== 'user') return
    const t = window.setTimeout(() => {
      for (const p of ['/app', '/calendar', '/spaces', '/profile']) void preload(p).catch(() => undefined)
    }, 1500)
    return () => window.clearTimeout(t)
  }, [status])

  if (status === 'offline') return <Offline />
  if (status === 'loading' && !wasSignedIn()) return null
  if (status === 'guest') return <Navigate to="/login" replace state={{ from: pathname + search + hash }} />
  return (
    <Shell>
      <Suspense fallback={null}>
        <Outlet />
      </Suspense>
    </Shell>
  )
}

/**
 * Страницы для гостей. Кто уже входил — сразу попадает внутрь и этих страниц не видит.
 * Кто вошёл прямо здесь, переходит плавно: карман с этой страницы становится карманом приложения.
 */
function Guest({ children }: { children: ReactNode }) {
  const { status } = useSession()
  const location = useLocation()
  const go = useGo()
  const wasGuest = useRef(false)
  if (status === 'guest') wasGuest.current = true
  const target = pathAfterLogin(location.search, location.state) ?? '/app'
  const notice = status === 'user' ? googleReturn(location.search)?.notice : null
  const told = useRef(false)

  useEffect(() => {
    if (!notice || told.current) return
    told.current = true
    toast(notice, { ttl: 9000 })
  }, [notice])

  useEffect(() => {
    if (status === 'user' && wasGuest.current) void go(target, { replace: true })
  }, [status, go, target])

  if (status === 'user' && !wasGuest.current) return <Navigate to={target} replace />
  if (status === 'offline') return <Offline />
  if (status === 'loading' && (wasSignedIn() || location.pathname === '/login')) return null
  return children
}

/** Вход, скорее всего, действует, но сервер не ответил. Пробуем снова сами, как только появится сеть. */
function Offline() {
  useEffect(() => {
    const again = () => void restore()
    window.addEventListener('online', again)
    const timer = window.setInterval(again, 15_000)
    return () => {
      window.removeEventListener('online', again)
      window.clearInterval(timer)
    }
  }, [])
  return (
    <main style={{ display: 'grid', placeItems: 'center', minHeight: '100dvh', padding: '1.5rem' }}>
      <Empty title="Нет связи с сервером" action={<Button look="primary" onClick={() => void restore()}>Повторить</Button>}>
        Проверьте интернет. Дела целы: они хранятся в вашем Google Календаре.
      </Empty>
    </main>
  )
}
