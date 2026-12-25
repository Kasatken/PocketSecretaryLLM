import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { ApiError, api, errorText } from '../../api/client'
import { MINUTE, addDays, deviceTimezone, startOfDay } from '../../lib/dates'
import { createStore, useStore } from '../../lib/store'
import { byTime, daysOf, toEvent, withSpaces, type ApiEvent, type CalEvent, type Overlay } from './event'

/**
 * События всех экранов лежат здесь один раз. «Сегодня», неделя и месяц — разные взгляды на одни данные,
 * поэтому переход между ними не ждёт сеть, а изменение видно сразу везде.
 */

export type Link = 'unknown' | 'linked' | 'unlinked' | 'lost'

/** Ответ моложе этого считается свежим; более старый показываем сразу, но обновляем в фоне. */
const FRESH = MINUTE

const events = new Map<string, CalEvent>()
const dayIndex = new Map<string, Set<string>>()
const daySnapshots = new Map<string, CalEvent[]>()
const EMPTY: CalEvent[] = []

/** События, с которыми прямо сейчас что-то делают: ответ сервера не должен затереть ещё не сохранённое. */
const busy = new Map<string, number>()
/** Удалённые на экране, но ещё не на сервере: пока можно отменить. */
const hidden = new Set<string>()
/** Когда событие последний раз меняли здесь. Ответ, запрошенный раньше этого момента, о перемене ещё не знает. */
const touched = new Map<string, number>()
/** Запросы об одном событии идут по очереди: «отметил и сразу снял» не должны обогнать друг друга в сети. */
const queues = new Map<string, Promise<unknown>>()

function touch(id: string) {
  touched.set(id, performance.now())
  if (touched.size > 500) for (const [k, t] of touched) if (performance.now() - t > 5 * MINUTE) touched.delete(k)
}

type Status = { link: Link; error: string | null; loading: number; loaded: Loaded[] }
type Loaded = { from: number; to: number; at: number }

const status = createStore<Status>({ link: 'unknown', error: null, loading: 0, loaded: [] })
const listeners = new Set<() => void>()
const inflight = new Map<string, Promise<void>>()

const notify = () => {
  for (const l of [...listeners]) l()
}

const subscribe = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}

// ─── Чтение ────────────────────────────────────────────────────────────────

/** События дня. Пока они не менялись, возвращается тот же массив — React не перерисовывает день зря. */
export function eventsOn(key: string): CalEvent[] {
  const saved = daySnapshots.get(key)
  if (saved) return saved
  const ids = dayIndex.get(key)
  const list = ids?.size ? [...ids].map((id) => events.get(id)!).sort(byTime) : EMPTY
  daySnapshots.set(key, list)
  return list
}

export function useDay(key: string): CalEvent[] {
  return useSyncExternalStore(
    subscribe,
    useCallback(() => eventsOn(key), [key]),
  )
}

export function useEvent(id: string | null): CalEvent | undefined {
  return useSyncExternalStore(
    subscribe,
    useCallback(() => (id ? events.get(id) : undefined), [id]),
  )
}

export const getEvent = (id: string) => events.get(id)

export const useLink = () => useStore(status, (s) => s.link)

function coverage(s: Status, from: number, to: number): Loaded | undefined {
  return s.loaded.find((r) => r.from <= from && r.to >= to)
}

/** Подписывает экран на промежуток дней и следит за свежестью. ready — данные уже есть, пусть даже старые. */
export function useRange(from: Date, to: Date): { ready: boolean; error: string | null } {
  const a = startOfDay(from).getTime()
  const b = addDays(startOfDay(to), 1).getTime()

  useEffect(() => {
    void loadRange(new Date(a), new Date(b))
    const refresh = () => {
      if (document.visibilityState === 'visible') void loadRange(new Date(a), new Date(b))
    }
    // Человек мог менять календарь в другом приложении — при возврате на вкладку обновляем.
    document.addEventListener('visibilitychange', refresh)
    const timer = window.setInterval(refresh, 5 * MINUTE)
    return () => {
      document.removeEventListener('visibilitychange', refresh)
      window.clearInterval(timer)
    }
  }, [a, b])

  return useStore(status, (s) => ({ ready: Boolean(coverage(s, a, b)) || isLinkMissing(s.link), error: s.error }))
}

const isLinkMissing = (l: Link) => l === 'unlinked' || l === 'lost'

// ─── Загрузка ──────────────────────────────────────────────────────────────

export function loadRange(from: Date, to: Date, force = false): Promise<void> {
  const a = from.getTime()
  const b = to.getTime()
  const known = coverage(status.get(), a, b)
  if (!force && known && Date.now() - known.at < FRESH) return Promise.resolve()
  const key = `${a}-${b}`
  const running = inflight.get(key)
  if (running) return running
  const job = fetchRange(a, b).finally(() => inflight.delete(key))
  inflight.set(key, job)
  return job
}

async function fetchRange(from: number, to: number) {
  status.set((s) => ({ ...s, loading: s.loading + 1 }))
  const asked = performance.now()
  const [min, max] = [new Date(from).toISOString(), new Date(to).toISOString()]
  try {
    const [calendar, spaces] = await Promise.all([
      api<{ linked: boolean; access_lost?: boolean; events: ApiEvent[] }>('/calendar/events', { query: { timeMin: min, timeMax: max } }),
      // Подписи «из пространства» — украшение: без них календарь всё равно должен открыться.
      api<{ overlays: Overlay[] }>('/spaces/calendar-overlays', { query: { time_min: min, time_max: max } }).catch(() => ({ overlays: [] })),
    ])
    const link: Link = calendar.linked ? 'linked' : calendar.access_lost ? 'lost' : 'unlinked'
    const list = link === 'linked' ? withSpaces((calendar.events ?? []).map(toEvent), spaces.overlays ?? []) : []
    replaceRange(from, to, list, asked)
    status.set((s) => ({
      ...s,
      link,
      error: null,
      loaded: [...s.loaded.filter((r) => r.from < from || r.to > to), { from, to, at: Date.now() }].slice(-12),
    }))
  } catch (e) {
    status.set((s) => ({ ...s, error: errorText(e, 'Календарь не загрузился.') }))
  } finally {
    status.set((s) => ({ ...s, loading: s.loading - 1 }))
  }
}

function replaceRange(from: number, to: number, list: CalEvent[], asked: number) {
  const keep = new Set(list.map((e) => e.id))
  const newer = (id: string) => busy.has(id) || (touched.get(id) ?? -1) >= asked
  for (const e of [...events.values()]) {
    if (e.start.getTime() < to && e.end.getTime() > from && !keep.has(e.id) && !newer(e.id)) drop(e.id)
  }
  for (const e of list) if (!newer(e.id) && !hidden.has(e.id)) put(e)
  notify()
}

// ─── Изменения в памяти ────────────────────────────────────────────────────

function put(e: CalEvent) {
  const old = events.get(e.id)
  if (old && same(old, e)) return
  if (old) unindex(old)
  events.set(e.id, e)
  for (const key of daysOf(e)) {
    let ids = dayIndex.get(key)
    if (!ids) dayIndex.set(key, (ids = new Set()))
    ids.add(e.id)
    daySnapshots.delete(key)
  }
}

function drop(id: string) {
  const e = events.get(id)
  if (!e) return
  unindex(e)
  events.delete(id)
}

function unindex(e: CalEvent) {
  for (const key of daysOf(e)) {
    dayIndex.get(key)?.delete(e.id)
    daySnapshots.delete(key)
  }
}

function same(a: CalEvent, b: CalEvent): boolean {
  return (
    a.title === b.title &&
    a.start.getTime() === b.start.getTime() &&
    a.end.getTime() === b.end.getTime() &&
    a.done === b.done &&
    a.tone === b.tone &&
    a.allDay === b.allDay &&
    a.space?.proposalId === b.space?.proposalId &&
    a.space?.synced === b.space?.synced
  )
}

/** Сервер создал события — ставим их на экран сразу, без повторной загрузки. */
export function insertEvents(raw: ApiEvent[]): CalEvent[] {
  const list = raw.map(toEvent)
  for (const e of list) {
    touch(e.id)
    put(e)
  }
  notify()
  return list
}

/** Убирает событие только с экрана: например, «призрак» предложения, у которого появилось настоящее дело. */
export function forgetEvent(id: string) {
  drop(id)
  notify()
}

/**
 * Меняет событие на экране сразу, а на сервере — следом. Не получилось — возвращает как было.
 * Пока запрос идёт, фоновое обновление это событие не трогает.
 */
export async function optimistic<T>(id: string, change: Partial<CalEvent>, commit: () => Promise<T>): Promise<T> {
  const before = events.get(id)
  busy.set(id, (busy.get(id) ?? 0) + 1)
  const turn = (queues.get(id) ?? Promise.resolve()).catch(() => undefined).then(commit)
  queues.set(id, turn)
  try {
    if (before) {
      put({ ...before, ...change })
      notify()
    }
    return await turn
  } catch (e) {
    const now = events.get(id)
    if (e instanceof ApiError && e.status === 404) drop(id)
    else if (before && now) put(undo(now, before, change))
    notify()
    throw e
  } finally {
    touch(id)
    const n = (busy.get(id) ?? 1) - 1
    if (n > 0) busy.set(id, n)
    else {
      busy.delete(id)
      queues.delete(id)
    }
  }
}

/** Возвращает только то, что меняли: следующая правка того же дела могла уже изменить остальное. */
function undo(now: CalEvent, before: CalEvent, change: Partial<CalEvent>): CalEvent {
  const back: Partial<CalEvent> = {}
  for (const k of Object.keys(change) as (keyof CalEvent)[]) if (now[k] === change[k]) Object.assign(back, { [k]: before[k] })
  return { ...now, ...back }
}

/** Убирает событие с экрана; вернуть можно, пока не вызван finish. */
export function hide(id: string): { restore: () => void; finish: () => void } {
  const e = events.get(id)
  hidden.add(id)
  drop(id)
  notify()
  return {
    restore: () => {
      hidden.delete(id)
      if (e) put(e)
      notify()
    },
    finish: () => {
      touch(id) // ответ, запрошенный до удаления, не должен вернуть его на экран
      hidden.delete(id)
    },
  }
}

export function patchEvent(raw: ApiEvent) {
  if (busy.has(raw.id) || hidden.has(raw.id)) return // дело уже меняют снова или удалили
  const old = events.get(raw.id)
  put({ ...toEvent(raw), space: old?.space })
  notify()
}

export const tz = deviceTimezone

/** Подтягивает соседние недели или месяцы заранее, чтобы перелистывание не ждало. */
export function prefetch(from: Date, to: Date) {
  const run = () => void loadRange(startOfDay(from), addDays(startOfDay(to), 1))
  const idle = window.requestIdleCallback as typeof window.requestIdleCallback | undefined // в Safari до 26 её нет
  if (idle) idle(run, { timeout: 2000 })
  else window.setTimeout(run, 400)
}
