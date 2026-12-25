import { useCallback, useRef, useSyncExternalStore } from 'react'

export type Store<T> = {
  get: () => T
  set: (next: T | ((prev: T) => T)) => void
  subscribe: (listener: () => void) => () => void
}

/** Крошечное хранилище вне React: сервисы меняют состояние напрямую, компоненты подписываются на нужную часть. */
export function createStore<T>(initial: T): Store<T> {
  let state = initial
  const listeners = new Set<() => void>()
  return {
    get: () => state,
    set: (next) => {
      const value = typeof next === 'function' ? (next as (prev: T) => T)(state) : next
      if (Object.is(value, state)) return
      state = value
      for (const l of [...listeners]) l()
    },
    subscribe: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  }
}

/** Компонент перерисуется, только если изменилось то, что вернул select. */
export function useStore<T, S = T>(store: Store<T>, select: (state: T) => S = (s) => s as unknown as S): S {
  const latest = useRef(select)
  latest.current = select
  const cache = useRef<{ value: S } | null>(null)
  const snapshot = useCallback(() => {
    const value = latest.current(store.get())
    if (!cache.current || !shallowEqual(cache.current.value, value)) cache.current = { value }
    return cache.current.value
  }, [store])
  return useSyncExternalStore(store.subscribe, snapshot)
}

export function shallowEqual(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true
  if (typeof a !== 'object' || typeof b !== 'object' || !a || !b) return false
  if (Array.isArray(a) !== Array.isArray(b)) return false
  const ka = Object.keys(a)
  const kb = Object.keys(b)
  return ka.length === kb.length && ka.every((k) => Object.is((a as Record<string, unknown>)[k], (b as Record<string, unknown>)[k]))
}
