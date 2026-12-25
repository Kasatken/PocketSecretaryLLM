import { useCallback } from 'react'
import { errorText } from '../../api/client'
import { useGo } from '../../app/nav'
import { clock, dayKey, relativeDay } from '../../lib/dates'
import { leave } from '../../motion/flip'
import { toast, toastError } from '../../ui/toast'
import { short } from '../calendar/actions'
import { forgetEvent, insertEvents } from '../calendar/store'
import { openPocket } from '../capture/pocketStore'
import { respond, type Proposal } from './api'
import { loadPending, putProposal } from './store'

/**
 * Ответ на предложение. Листок уходит с экрана сразу, не дожидаясь сервера; не вышло — возвращается.
 * Принятое дело тут же встаёт в календарь.
 */
export function useAnswer() {
  const go = useGo()
  return useCallback(
    async (p: Proposal, status: 'accepted' | 'declined', note: string, el: HTMLElement | null): Promise<boolean> => {
      const leaving = el ? leave(el, status === 'accepted' && p.proposed_start ? 'pocket' : 'fade') : null
      try {
        const r = await respond(p.space_id, p.id, status, note.trim())
        await leaving?.finished.catch(() => undefined)
        putProposal(r.proposal ?? { ...p, status, assignee_note: note.trim() })
        void loadPending()

        if (status === 'declined') toast('Отказ отправлен')
        else if (r.event) {
          forgetEvent(`space-proposal-${p.id}`) // вместо «призрака» — настоящее дело
          const [e] = insertEvents([r.event])
          toast(`«${short(e.title)}» — ${relativeDay(e.start)}, ${clock(e.start)}`, {
            action: { label: 'Показать', run: () => void go(`/calendar?day=${dayKey(e.start)}`) },
          })
        } else if (r.calendar_warning) toastError(r.calendar_warning)
        else toast('Принято. Когда сделаете?', { ttl: 9000, action: { label: 'Выбрать время', run: () => openPocket({ text: p.title }) } })
        return true
      } catch (e) {
        leaving?.cancel()
        toastError(errorText(e, 'Ответ не отправился.'))
        return false
      }
    },
    [go],
  )
}
