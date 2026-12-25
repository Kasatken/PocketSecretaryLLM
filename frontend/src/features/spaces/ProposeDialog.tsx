import { useRef, useState, type FormEvent } from 'react'
import { errorText } from '../../api/client'
import { atMinute, fromKey } from '../../lib/dates'
import { Avatar, Button, TextArea } from '../../ui'
import { Dialog } from '../../ui/Dialog'
import { radioKeys } from '../../ui/radioKeys'
import { toast } from '../../ui/toast'
import { useOpenings } from '../../ui/useOpenings'
import { parseText, type Draft } from '../capture/capture'
import { DraftRow } from '../capture/DraftRow'
import rows from '../capture/DraftRow.module.css'
import { complete, dayLabel, minuteOf, timeLabel } from '../capture/draft'
import { PhraseInput } from '../capture/PhraseInput'
import { usePreview } from '../capture/usePreview'
import { createProposal, type SpaceMember } from './api'
import { putProposal } from './store'
import { memberName } from './words'
import s from './forms.module.css'

/** Предложить дело участнику. Пишется той же фразой, что и своё: «в пятницу в 12 замер кухни». */
export function ProposeDialog({ open, onClose, spaceId, people }: { open: boolean; onClose: () => void; spaceId: number; people: SpaceMember[] }) {
  return (
    <Dialog open={open} onClose={onClose} label="Предложить дело">
      <Propose key={useOpenings(open)} spaceId={spaceId} people={people} onClose={onClose} />
    </Dialog>
  )
}

function Propose({ spaceId, people, onClose }: { spaceId: number; people: SpaceMember[]; onClose: () => void }) {
  const [who, setWho] = useState(people[0]?.user_id ?? 0)
  const [text, setText] = useState('')
  const [edits, setEdits] = useState<Record<number, Partial<Draft>>>({})
  const [details, setDetails] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const preview = usePreview(text)
  /** Сколько дел уже ушло: повтор после ошибки не должен предложить их второй раз. */
  const sent = useRef(0)
  const drafts = (preview?.data.tasks ?? []).map((t, i) => complete(t, null, edits[i]))
  const timeless = drafts.some((d) => !d.date || !d.time)
  const person = people.find((p) => p.user_id === who)

  const send = async () => {
    if (busy || !text.trim()) return
    setBusy(true)
    setError(null)
    // Enter нажали раньше, чем приехал разбор последних слов: ждём его, а не отправляем прошлый.
    const fresh = preview?.of === text ? preview.data : await parseText(text, AbortSignal.timeout(8000)).catch(() => null)
    if (!fresh) {
      setBusy(false)
      return setError('Сервер не ответил. Попробуйте ещё раз.')
    }
    const drafts = fresh.tasks.map((t, i) => complete(t, null, edits[i]))
    // Фразу не разобрали — предлагаем её как есть: договориться о времени люди смогут сами.
    const list = drafts.length ? drafts : [{ title: text.trim() }]
    try {
      for (const d of list.slice(sent.current)) {
        putProposal(await createProposal(spaceId, { assignee_id: who, ...toProposal(d, details?.trim() ?? '') }))
        sent.current++
      }
      onClose()
      toast(list.length > 1 ? 'Предложения отправлены' : 'Предложение отправлено')
    } catch (e) {
      setError(errorText(e, 'Не отправилось.'))
      setBusy(false)
    }
  }

  return (
    <form
      className={s.form}
      onSubmit={(e: FormEvent) => {
        e.preventDefault()
        void send()
      }}
    >
      <h2>Предложить дело</h2>
      <div>
        <p className={s.label}>Кому</p>
        <div className={s.people} role="radiogroup" aria-label="Кому" onKeyDown={radioKeys}>
          {people.map((p) => (
            <button key={p.user_id} type="button" role="radio" aria-checked={p.user_id === who} tabIndex={p.user_id === who ? 0 : -1} className={s.person} onClick={() => setWho(p.user_id)}>
              <Avatar name={memberName(p)} src={p.avatar_url} size={28} />
              {memberName(p)}
            </button>
          ))}
        </div>
      </div>

      <div className={s.phrase}>
        <PhraseInput
          value={text}
          preview={preview}
          data-autofocus
          maxLength={500}
          placeholder="Например, «в пятницу в 12 замер кухни»"
          aria-label="Что и когда нужно сделать"
          onChange={(t) => {
            setText(t)
            setEdits({})
            sent.current = 0
            setError(null)
          }}
          onSubmit={() => void send()}
        />
      </div>

      {drafts.length ? (
        <ul className={rows.list}>
          {drafts.map((d, i) => (
            <DraftRow key={i} draft={d} foreign onEdit={(change) => setEdits((e) => ({ ...e, [i]: { ...e[i], ...change } }))} />
          ))}
        </ul>
      ) : null}

      {error ? (
        <p className={s.alert} role="alert">
          {error}
        </p>
      ) : drafts.length && timeless ? (
        <p className={s.hint}>Точного времени нет — {person ? memberName(person) : 'исполнитель'} выберет его после согласия.</p>
      ) : null}

      {details === null ? (
        <Button look="quiet" className={s.more} onClick={() => setDetails('')}>
          Добавить подробности
        </Button>
      ) : (
        <TextArea label="Подробности" value={details} maxLength={8000} rows={3} autoFocus onChange={(e) => setDetails(e.target.value)} />
      )}

      <div className={s.actions}>
        <Button onClick={onClose}>Отмена</Button>
        <Button look="primary" type="submit" busy={busy} disabled={!text.trim()}>
          Предложить
        </Button>
      </div>
    </form>
  )
}

/** Дело с точным временем встанет в календарь само; остальное пересказываем словами в описании, чтобы не потерять. */
function toProposal(d: Draft, details: string) {
  if (d.date && d.time) {
    const start = atMinute(fromKey(d.date), minuteOf(d.time))
    const end = new Date(start.getTime() + (d.duration || d.guess || 60) * 60_000)
    return { title: d.title, description: details, proposed_start: start.toISOString(), proposed_end: end.toISOString() }
  }
  const known = [d.date || d.until ? dayLabel(d) : '', d.part || d.after || d.deadline ? timeLabel(d) : ''].filter(Boolean).join(', ')
  return { title: d.title, description: [details, known && `Когда: ${known}`].filter(Boolean).join('\n') }
}
