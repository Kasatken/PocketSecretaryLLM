import { createStore, useStore } from '../lib/store'
import { useLast } from '../lib/useLast'
import { Button } from './index'
import { Dialog } from './Dialog'
import s from './confirm.module.css'

type Ask = { title: string; text: string; action: string; resolve: (yes: boolean) => void }

const asking = createStore<Ask | null>(null)

/**
 * Вопрос перед тем, что нельзя вернуть. Обратимые действия не переспрашиваем — у них есть «Вернуть» в уведомлении.
 * action — что произойдёт, словами: «Удалить», а не «ОК».
 */
export function confirm(question: Omit<Ask, 'resolve'>): Promise<boolean> {
  return new Promise((resolve) => asking.set({ ...question, resolve }))
}

export function ConfirmHost() {
  const ask = useStore(asking)
  const shown = useLast(ask)
  const answer = (yes: boolean) => {
    ask?.resolve(yes)
    asking.set(null)
  }
  return (
    <Dialog open={Boolean(ask)} onClose={() => answer(false)} label={shown?.title ?? ''}>
      {shown ? (
        <div className={s.ask}>
          <h2>{shown.title}</h2>
          <p>{shown.text}</p>
          <div className={s.actions}>
            <Button onClick={() => answer(false)}>Оставить</Button>
            <Button className={s.yes} onClick={() => answer(true)}>
              {shown.action}
            </Button>
          </div>
        </div>
      ) : null}
    </Dialog>
  )
}
