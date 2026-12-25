import { errorText } from '../api/client'
import { toast, toastError } from './toast'

/** Ещё не отправленные удаления: если вкладку закрывают, отправляем их немедленно. */
const pending = new Set<() => void>()

window.addEventListener('pagehide', () => {
  for (const send of [...pending]) send()
})

/**
 * Действие вместо вопроса «вы уверены?»: на экране оно уже случилось, а на сервер уйдёт, когда истечёт время на «Вернуть».
 * focus — действовали с клавиатуры: кнопка «Вернуть» получает фокус, иначе до неё десятки нажатий Tab.
 */
export function undoable(text: string, o: { send: (keepalive: boolean) => Promise<unknown>; restore: () => void; done?: () => void; failed: string; focus?: boolean }) {
  let decided = false
  const send = async (keepalive: boolean) => {
    if (decided) return
    decided = true
    pending.delete(flush)
    try {
      await o.send(keepalive)
      o.done?.()
    } catch (e) {
      o.restore()
      toastError(errorText(e, o.failed))
    }
  }
  const flush = () => void send(true)
  pending.add(flush)
  toast(text, {
    ttl: 6000,
    focus: o.focus,
    onExpire: () => void send(false),
    action: {
      label: 'Вернуть',
      run: () => {
        decided = true
        pending.delete(flush)
        o.restore()
      },
    },
  })
}
