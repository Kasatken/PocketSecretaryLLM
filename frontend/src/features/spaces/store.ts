import { useEffect } from 'react'
import { errorText } from '../../api/client'
import { MINUTE } from '../../lib/dates'
import { createStore, useStore } from '../../lib/store'
import { listSpaces, loadSpace, pendingProposals, type PendingProposal, type Proposal, type Space, type SpaceMember } from './api'

/**
 * Пространства и предложения. Держим последнее известное: список и экран пространства открываются сразу,
 * а свежие данные подъезжают следом.
 */
export type Detail = { space: Space; members: SpaceMember[]; proposals: Proposal[] }

type State = {
  list: Space[] | null
  listError: string | null
  details: Record<number, Detail>
  detailErrors: Record<number, string>
  /** Ждут моего ответа — по всем пространствам сразу. */
  pending: PendingProposal[]
  pendingLoaded: boolean
}

const spaces = createStore<State>({ list: null, listError: null, details: {}, detailErrors: {}, pending: [], pendingLoaded: false })

/** Список готов вместе с предложениями: иначе они вклинятся между строками уже нарисованного экрана. */
export const useSpaces = () => useStore(spaces, (s) => ({ list: s.pendingLoaded ? s.list : null, error: s.listError }))
export const usePending = () => useStore(spaces, (s) => s.pending)

export async function loadSpaces() {
  try {
    const list = await listSpaces()
    spaces.set((s) => ({ ...s, list, listError: null }))
  } catch (e) {
    spaces.set((s) => ({ ...s, listError: errorText(e, 'Пространства не загрузились.') }))
  }
}

/** Экран пространства. known — то, что уже известно из списка: название рисуется сразу. */
export function useSpace(id: number): { known: Space | undefined; detail: Detail | undefined; error: string | undefined } {
  useEffect(() => {
    void loadDetail(id)
    // Отправили ссылку в мессенджере и вернулись — новый участник уже должен быть на экране.
    const back = () => {
      if (document.visibilityState === 'visible') void loadDetail(id)
    }
    document.addEventListener('visibilitychange', back)
    return () => document.removeEventListener('visibilitychange', back)
  }, [id])
  return useStore(spaces, (s) => ({ known: s.details[id]?.space ?? s.list?.find((x) => x.id === id), detail: s.details[id], error: s.detailErrors[id] }))
}

/** Растёт при каждом изменении предложений здесь: ответ, запрошенный раньше, о нём ещё не знает. */
let epoch = 0

export async function loadDetail(id: number): Promise<void> {
  const asked = epoch
  try {
    const detail = await loadSpace(id)
    if (asked !== epoch) return loadDetail(id)
    spaces.set((s) => ({ ...s, details: { ...s.details, [id]: detail }, detailErrors: without(s.detailErrors, id) }))
  } catch (e) {
    spaces.set((s) => ({ ...s, detailErrors: { ...s.detailErrors, [id]: errorText(e, 'Пространство не загрузилось.') } }))
  }
}

export async function loadPending(): Promise<void> {
  const asked = epoch
  try {
    const pending = await pendingProposals()
    if (asked !== epoch) return loadPending()
    spaces.set((s) => ({ ...s, pending, pendingLoaded: true }))
  } catch {
    // Счётчик в меню не стоит того, чтобы показывать ошибку.
    spaces.set((s) => ({ ...s, pendingLoaded: true }))
  }
}

/** Следит за новыми предложениями, пока вкладка на виду. */
export function usePendingPolling() {
  useEffect(() => {
    const check = () => {
      if (document.visibilityState === 'visible') void loadPending()
    }
    check()
    const timer = window.setInterval(check, 2 * MINUTE)
    document.addEventListener('visibilitychange', check)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', check)
    }
  }, [])
}

// ─── Изменения на экране сразу ─────────────────────────────────────────────

export function putProposal(p: Proposal) {
  epoch++
  spaces.set((s) => {
    const d = s.details[p.space_id]
    const pending = p.status === 'pending' ? s.pending : s.pending.filter((x) => x.id !== p.id)
    if (!d) return { ...s, pending }
    const known = d.proposals.some((x) => x.id === p.id)
    const proposals = known ? d.proposals.map((x) => (x.id === p.id ? p : x)) : [p, ...d.proposals]
    return { ...s, pending, details: { ...s.details, [p.space_id]: { ...d, proposals } } }
  })
}

export function addSpace(space: Space) {
  spaces.set((s) => ({ ...s, list: [space, ...(s.list ?? []).filter((x) => x.id !== space.id)] }))
}

export function forgetSpace(id: number) {
  spaces.set((s) => ({
    ...s,
    list: s.list?.filter((x) => x.id !== id) ?? null,
    details: without(s.details, id),
    pending: s.pending.filter((p) => p.space_id !== id),
  }))
}

export function forgetMember(spaceId: number, userId: number) {
  spaces.set((s) => {
    const d = s.details[spaceId]
    return d ? { ...s, details: { ...s.details, [spaceId]: { ...d, members: d.members.filter((m) => m.user_id !== userId) } } } : s
  })
}

function without<T>(map: Record<number, T>, id: number): Record<number, T> {
  const { [id]: _, ...rest } = map
  return rest
}
