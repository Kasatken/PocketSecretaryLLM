import { Check } from '../../ui/Check'
import { setDone } from './actions'
import type { CalEvent } from './event'

/** Пуговица дела: отмечает его сделанным. */
export const CheckButton = ({ event: e, disabled }: { event: CalEvent; disabled?: boolean }) => (
  <Check checked={e.done} label={`Сделано: ${e.title}`} disabled={disabled} onToggle={(at) => void setDone(e, !e.done, at)} />
)
