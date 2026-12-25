import { useRef } from 'react'

/** Сколько раз окно открывали. Как key — чистая форма при каждом открытии, но не пустеющая на глазах при закрытии. */
export function useOpenings(open: boolean): number {
  const count = useRef(0)
  const was = useRef(false)
  if (open && !was.current) count.current++
  was.current = open
  return count.current
}
