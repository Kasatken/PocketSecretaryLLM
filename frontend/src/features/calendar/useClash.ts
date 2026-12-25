import { useEffect } from 'react'
import { dayKey } from '../../lib/dates'
import type { CalEvent } from './event'
import { prefetch, useDay } from './store'

/** Что уже стоит в календаре на это время. День подгружается сам. */
export function useClash(start: Date | undefined, end: Date | undefined): CalEvent | undefined {
  const key = start ? dayKey(start) : ''
  const events = useDay(key)
  useEffect(() => {
    if (start) prefetch(start, start)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  return start && end ? events.find((e) => !e.allDay && !e.isBreak && e.start < end && e.end > start) : undefined
}
