import { Check } from '../../ui/Check'
import { setDone } from './actions'
import type { CalEvent } from './event'

/** Пуговица дела: отмечает его сделанным. onDone — успеть отправить карточку в карман, пока она ещё на экране. */
export const CheckButton = ({ event: e, disabled, onDone }: { event: CalEvent; disabled?: boolean; onDone?: () => void }) => (
  <Check
    checked={e.done}
    label={`Сделано: ${e.title}`}
    disabled={disabled}
    onToggle={(at) => {
      if (!e.done) onDone?.()
      void setDone(e, !e.done, at)
    }}
  />
)
