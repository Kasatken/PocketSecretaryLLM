import { useRef } from 'react'

/** Последнее непустое значение: окну есть что показывать, пока оно закрывается. */
export function useLast<T>(value: T | null | undefined): T | null {
  const ref = useRef<T | null>(value ?? null)
  if (value != null) ref.current = value
  return ref.current
}
