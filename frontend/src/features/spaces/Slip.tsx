import { MessageSquareText } from 'lucide-react'
import { useMemo, useRef, useState, type CSSProperties } from 'react'
import { clock } from '../../lib/dates'
import { sharedName } from '../../motion/viewTransition'
import { Avatar, Button, IconButton, TextField } from '../../ui'
import { short } from '../calendar/actions'
import { useClash } from '../calendar/useClash'
import type { Face, Proposal } from './api'
import { useAnswer } from './useAnswer'
import { whenLabel } from './words'
import s from './Slip.module.css'

/** Листок с просьбой: кто просит, что и когда. Ответить можно прямо здесь. */
export function Slip({ proposal: p, author }: { proposal: Proposal; author: Face }) {
  const answer = useAnswer()
  const ref = useRef<HTMLLIElement>(null)
  const [note, setNote] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [start, end] = useMemo(
    () => (p.proposed_start && p.proposed_end ? [new Date(p.proposed_start), new Date(p.proposed_end)] : [undefined, undefined]),
    [p.proposed_start, p.proposed_end],
  )
  const clash = useClash(start, end)

  const reply = async (status: 'accepted' | 'declined') => {
    setBusy(true)
    if (!(await answer(p, status, note ?? '', ref.current))) setBusy(false)
  }

  return (
    <li ref={ref} className={s.slip} data-paper data-flip={`p-${p.id}`} style={{ viewTransitionName: sharedName('slip', String(p.id)), viewTransitionClass: 'card' } as CSSProperties}>
      <p className={s.from}>
        <Avatar name={author.name} src={author.avatar} size={24} />
        {author.name}
      </p>
      <h3>{p.title}</h3>
      <p className={s.when}>{whenLabel(p)}</p>
      {clash ? (
        <p className={s.clash}>
          В это время у вас «{short(clash.title, 32)}», {clock(clash.start)}–{clock(clash.end)}
        </p>
      ) : null}
      {p.description ? <p className={s.text}>{p.description}</p> : null}
      {note !== null ? <TextField label="Комментарий к ответу" className={s.note} value={note} maxLength={500} autoFocus onChange={(e) => setNote(e.target.value)} /> : null}
      <div className={s.actions}>
        <Button look="primary" disabled={busy} onClick={() => void reply('accepted')}>
          Принять
        </Button>
        <Button disabled={busy} onClick={() => void reply('declined')}>
          Отказаться
        </Button>
        {note === null ? (
          <IconButton label="Ответить с комментарием" onClick={() => setNote('')}>
            <MessageSquareText size={18} aria-hidden />
          </IconButton>
        ) : null}
      </div>
    </li>
  )
}
