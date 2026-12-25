import { lazy, useState, type ComponentType } from 'react'

type Module = { default: ComponentType }
type Screen = ComponentType & { preload: () => Promise<void> }

/**
 * Экран со своим куском кода. Если код уже загружен заранее, рисуется сразу, без пустого кадра —
 * иначе переход между экранами успел бы показать заглушку.
 */
function screen(load: () => Promise<Module>): Screen {
  let ready: ComponentType | null = null
  let loading: Promise<void> | null = null
  const Lazy = lazy(load)

  const Component = () => {
    const [Body] = useState<ComponentType>(() => ready ?? Lazy)
    return <Body />
  }
  return Object.assign(Component, {
    preload: () =>
      (loading ??= load().then(
        (m) => {
          ready = m.default
        },
        (e) => {
          loading = null
          throw e
        },
      )),
  })
}

export const Today = screen(() => import('../features/today/Today'))
export const Calendar = screen(() => import('../features/calendar/Calendar'))
export const Spaces = screen(() => import('../features/spaces/Spaces'))
export const Space = screen(() => import('../features/spaces/Space'))
export const Profile = screen(() => import('../features/profile/Profile'))
export const Landing = screen(() => import('../pages/Landing'))
export const Auth = screen(() => import('../pages/Auth'))
export const Privacy = screen(() => import('../pages/Privacy'))
export const PersonalData = screen(() => import('../pages/PersonalData'))

const BY_PATH: [RegExp, Screen][] = [
  [/^\/app/, Today],
  [/^\/calendar/, Calendar],
  [/^\/spaces\/./, Space],
  [/^\/spaces/, Spaces],
  [/^\/profile/, Profile],
  [/^\/login/, Auth],
  [/^\/privacy/, Privacy],
  [/^\/personal-data/, PersonalData],
  [/^\/$/, Landing],
]

export function preload(path: string): Promise<void> {
  const clean = path.split(/[?#]/)[0]
  return BY_PATH.find(([re]) => re.test(clean))?.[1].preload() ?? Promise.resolve()
}
