import { useCallback, useSyncExternalStore } from 'react'

export const PHONE = '(max-width: 760px)'

/** Подходит ли экран под условие; перерисовывает при повороте телефона и изменении окна. */
export function useMedia(query: string): boolean {
  const subscribe = useCallback(
    (changed: () => void) => {
      const mq = window.matchMedia(query)
      mq.addEventListener('change', changed)
      return () => mq.removeEventListener('change', changed)
    },
    [query],
  )
  return useSyncExternalStore(subscribe, () => window.matchMedia(query).matches)
}
