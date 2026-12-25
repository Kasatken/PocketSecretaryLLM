import { createStore, useStore } from '../lib/store'

export type ThemeChoice = 'system' | 'light' | 'dark'

const KEY = 'theme'
const system = window.matchMedia('(prefers-color-scheme: dark)')

function saved(): ThemeChoice {
  try {
    const t = localStorage.getItem(KEY)
    return t === 'light' || t === 'dark' ? t : 'system'
  } catch {
    return 'system'
  }
}

const theme = createStore<ThemeChoice>(saved())
export const useTheme = () => useStore(theme)

function apply() {
  const choice = theme.get()
  const dark = choice === 'dark' || (choice === 'system' && system.matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#101612' : '#edf1ea')
}

export function setTheme(choice: ThemeChoice) {
  theme.set(choice)
  try {
    if (choice === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, choice)
  } catch {
    /* приватный режим: тема проживёт до закрытия вкладки */
  }
  apply()
}

/** Следит за сменой темы в системе, пока выбрано «как в системе». */
export function watchTheme() {
  apply()
  system.addEventListener('change', apply)
}
