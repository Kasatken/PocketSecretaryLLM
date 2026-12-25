import type { MouseEvent, ReactNode } from 'react'
import { useCallback } from 'react'
import { NavLink, useNavigate, type NavLinkProps, type NavigateOptions } from 'react-router-dom'
import { transition } from '../motion/viewTransition'
import { cx } from '../ui'
import { preload } from './screens'
import s from './nav.module.css'

/** Переход на экран: сначала загружаем его код, потом перестраиваемся — без мелькания пустоты. */
export function useGo() {
  const navigate = useNavigate()
  return useCallback(
    async (to: string, options?: NavigateOptions) => {
      const mine = ++latest
      await preload(to).catch(() => undefined) // не загрузилось — экран ошибки покажет сам маршрут
      if (mine !== latest) return // пока грузился код, человек уже выбрал другой экран
      const { pathname, search } = window.location
      const same = to === pathname + search
      await transition(() => {
        navigate(to, same ? { ...options, replace: true } : options)
        if (to.split(/[?#]/)[0] !== pathname || same) window.scrollTo(0, 0)
      })
    },
    [navigate],
  )
}

/** Номер последнего перехода — один на все ссылки. */
let latest = 0

const plainClick = (e: MouseEvent) => e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey

/** Ссылка между экранами. Код нужного экрана начинает грузиться, ещё пока к ссылке ведут курсор. */
export function AppLink({ to, onClick, ...rest }: Omit<NavLinkProps, 'to'> & { to: string }) {
  const go = useGo()
  const warm = () => void preload(to).catch(() => undefined)
  return (
    <NavLink
      to={to}
      onPointerEnter={warm}
      onFocus={warm}
      onClick={(e) => {
        onClick?.(e)
        if (e.defaultPrevented || !plainClick(e)) return
        e.preventDefault()
        void go(to)
      }}
      {...rest}
    />
  )
}

export function NavTab({ to, icon, label, badge = 0 }: { to: string; icon: ReactNode; label: string; badge?: number }) {
  return (
    <AppLink to={to} className={({ isActive }) => cx(s.tab, isActive && s.tabActive)}>
      <span className={s.tabIcon}>
        {icon}
        {badge ? <span className={s.badge}>{badge > 9 ? '9+' : badge}</span> : null}
      </span>
      {label}
      {badge ? <span className="visually-hidden">, ждут ответа: {badge}</span> : null}
    </AppLink>
  )
}
