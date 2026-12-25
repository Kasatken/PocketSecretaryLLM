import { useCallback, useEffect, useRef, useState } from 'react'
import { errorText } from '../api/client'

type Loaded<T> = { data: T | null; error: string | null; loading: boolean; reload: () => Promise<void> }

/** Данные одного блока экрана. С lazy = true ждёт, пока reload вызовут по кнопке. */
export function useLoad<T>(load: () => Promise<T>, { lazy = false } = {}): Loaded<T> {
  const [state, setState] = useState<Omit<Loaded<T>, 'reload'>>({ data: null, error: null, loading: !lazy })
  const latest = useRef(load)
  latest.current = load
  const alive = useRef(true)

  const reload = useCallback(async () => {
    setState((s) => ({ ...s, loading: true, error: null }))
    try {
      const data = await latest.current()
      if (alive.current) setState({ data, error: null, loading: false })
    } catch (e) {
      if (alive.current) setState((s) => ({ ...s, error: errorText(e), loading: false }))
    }
  }, [])

  useEffect(() => {
    alive.current = true
    if (!lazy) void reload()
    return () => {
      alive.current = false
    }
  }, [lazy, reload])

  return { ...state, reload }
}
