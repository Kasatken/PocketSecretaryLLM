import { api, errorText } from '../../api/client'
import { clock, relativeDay } from '../../lib/dates'
import { toast, toastError } from '../../ui/toast'
import { undoable } from '../../ui/undoable'
import { celebrate } from '../progress/celebrate'
import { currentUser, setUser, type User } from '../session/session'
import { isGhost, onScreen, type ApiEvent, type CalEvent, type Change } from './event'
import { hide, optimistic, patchEvent, tz } from './store'

const path = (id: string) => `/calendar/events/${encodeURIComponent(id)}`

/** Отметить сделанным или снять отметку. at — где нажали: оттуда вылетит «+25». */
export async function setDone(e: CalEvent, done: boolean, at: { x: number; y: number } | null = null) {
  if (isGhost(e)) return
  const before = currentUser()
  try {
    const r = await optimistic(e.id, { done }, () =>
      api<{ already_completed: boolean; user: User }>(`${path(e.id)}/complete`, { method: done ? 'POST' : 'DELETE' }),
    )
    setUser(r.user)
    if (done && !r.already_completed) celebrate(before, r.user, at)
  } catch (err) {
    toastError(errorText(err, 'Отметка не сохранилась.'))
  }
}

/** Меняет дело сразу на экране; сервер догоняет, а при неудаче всё возвращается. */
export async function updateEvent(e: CalEvent, change: Change): Promise<boolean> {
  try {
    const r = await optimistic(e.id, onScreen(change), () =>
      api<{ event: ApiEvent }>(path(e.id), {
        method: 'PATCH',
        body: {
          title: change.title,
          color_id: change.tone ? String(change.tone) : undefined,
          start: change.start?.toISOString(),
          end: change.end?.toISOString(),
          day: change.day,
          end_day: change.endDay,
          tz: tz(),
        },
      }),
    )
    patchEvent(r.event)
    return true
  } catch (err) {
    toastError(errorText(err, 'Изменение не сохранилось.'))
    return false
  }
}

/** Перенос с возможностью передумать. */
export async function moveEvent(e: CalEvent, start: Date, end: Date) {
  if (isGhost(e) || (start.getTime() === e.start.getTime() && end.getTime() === e.end.getTime() && !e.allDay)) return
  if (!(await updateEvent(e, { start, end }))) return
  toast(`«${short(e.title)}» — ${relativeDay(start)}, ${clock(start)}`, {
    action: e.allDay ? undefined : { label: 'Вернуть', run: () => void updateEvent({ ...e, start, end }, { start: e.start, end: e.end }) },
  })
}

// ─── Удаление ──────────────────────────────────────────────────────────────

/** Дело исчезает сразу; focus — удаляли с клавиатуры. */
export function removeEvent(e: CalEvent, focus = false) {
  if (isGhost(e)) return
  const hidden = hide(e.id)
  undoable(`«${short(e.title)}» удалено`, {
    send: (keepalive) => api(path(e.id), { method: 'DELETE', keepalive }),
    done: hidden.finish,
    restore: hidden.restore,
    failed: 'Дело не удалилось.',
    focus,
  })
}

export const short = (title: string, max = 40) => (title.length > max ? `${title.slice(0, max - 1).trimEnd()}…` : title)

/** Отмена только что добавленного: удаляем сразу, без второго вопроса. */
export async function discard(list: CalEvent[]) {
  const hidden = list.map((e) => ({ e, h: hide(e.id) }))
  const results = await Promise.allSettled(hidden.map(({ e }) => api(path(e.id), { method: 'DELETE' })))
  const failed = results.filter((r, i) => {
    if (r.status === 'fulfilled') hidden[i].h.finish()
    else hidden[i].h.restore()
    return r.status === 'rejected'
  })
  if (failed.length) toastError('Отменить не получилось. Удалите дело вручную.')
}
