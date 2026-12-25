import { api, errorText } from '../../api/client'
import { createStore, useStore } from '../../lib/store'
import { toast, toastError } from '../../ui/toast'
import { undoable } from '../../ui/undoable'
import type { Outcome } from '../capture/capture'
import { clock, relativeDay } from '../../lib/dates'
import { insertEvents, tz } from '../calendar/store'
import { short } from '../calendar/actions'
import { parseIdea, type Idea } from './idea'

export type { Idea } from './idea'

type Backlog = { ideas: Idea[]; loaded: boolean; error: string | null }

const backlog = createStore<Backlog>({ ideas: [], loaded: false, error: null })

export const useBacklog = () => useStore(backlog)
/** Для броска: обработчик не должен помнить старый список. */
export const ideaById = (id: string) => backlog.get().ideas.find((i) => i.id === id)

let loading: Promise<void> | null = null

export function loadIdeas(force = false): Promise<void> {
  if (backlog.get().loaded && !force) return Promise.resolve()
  loading ??= api<{ ideas: Idea[] }>('/backlog/ideas')
    .then(
      ({ ideas }) => backlog.set({ ideas: ideas ?? [], loaded: true, error: null }),
      (e) => backlog.set((b) => ({ ...b, error: errorText(e, 'Идеи не загрузились.') })),
    )
    .finally(() => {
      loading = null
    })
  return loading
}

export async function addIdea(text: string): Promise<void> {
  const draft = parseIdea(text, backlog.get().ideas)
  if (!draft.body) return
  const { idea } = await api<{ idea: Idea }>('/backlog/ideas', { method: 'POST', body: draft })
  backlog.set((b) => ({ ...b, ideas: [idea, ...b.ideas] }))
}

export async function addIdeas(bodies: string[]) {
  for (const body of bodies) await addIdea(body)
}

const without = (id: string) => (b: Backlog): Backlog => ({ ...b, ideas: b.ideas.filter((i) => i.id !== id) })

function putBack(idea: Idea, index: number) {
  backlog.set((b) => {
    if (b.ideas.some((i) => i.id === idea.id)) return b
    const ideas = [...b.ideas]
    ideas.splice(Math.min(index, ideas.length), 0, idea)
    return { ...b, ideas }
  })
}

/** Убирает идею сразу, а на сервере — когда истечёт время на отмену. */
export function removeIdea(idea: Idea, focus = false) {
  const index = backlog.get().ideas.findIndex((i) => i.id === idea.id)
  backlog.set(without(idea.id))
  undoable(`«${short(idea.body)}» удалено`, {
    send: (keepalive) => api(`/backlog/ideas/${idea.id}`, { method: 'DELETE', keepalive }),
    restore: () => putBack(idea, index),
    failed: 'Идея не удалилась.',
    focus,
  })
}

/** Ставит идею в календарь. Время можно не называть — сервер найдёт свободное. Возвращает id события. */
export async function scheduleIdea(idea: Idea, date: string, time?: string): Promise<string | null> {
  const index = backlog.get().ideas.findIndex((i) => i.id === idea.id)
  backlog.set(without(idea.id))
  try {
    const out = await api<Outcome & { warning?: string }>(`/backlog/ideas/${idea.id}/schedule`, { method: 'POST', body: { date, start_time: time, tz: tz() } })
    const [event] = insertEvents(out.events)
    toast(out.warning ?? `«${short(idea.body)}» — ${relativeDay(event.start)}${event.allDay ? '' : `, ${clock(event.start)}`}`)
    return event.id
  } catch (e) {
    putBack(idea, index)
    toastError(errorText(e, 'Не получилось поставить в календарь.'))
    return null
  }
}
