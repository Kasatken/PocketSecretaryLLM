import { CalendarPlus, Plus, X } from 'lucide-react'
import { useEffect, useRef, useState, type CSSProperties, type DragEvent, type FormEvent } from 'react'
import { errorText } from '../../api/client'
import { addDays, dayKey } from '../../lib/dates'
import { useLast } from '../../lib/useLast'
import { useFlip } from '../../motion/flip'
import { Button, IconButton, Skeleton } from '../../ui'
import { Dialog, type Anchor } from '../../ui/Dialog'
import { toastError } from '../../ui/toast'
import { toneVar } from '../calendar/event'
import { addIdea, loadIdeas, removeIdea, scheduleIdea, useBacklog, type Idea } from './store'
import s from './Backlog.module.css'

export const IDEA_MIME = 'application/x-pocketsecret-idea'

/** Дела без даты: записать, а позже одним нажатием или перетаскиванием поставить в день. */
export function Backlog({ limit, draggable = false }: { limit?: number; draggable?: boolean }) {
  const { ideas, loaded, error } = useBacklog()
  const [all, setAll] = useState(false)
  const [text, setText] = useState('')
  const [picking, setPicking] = useState<{ idea: Idea; anchor: Anchor } | null>(null)
  const picked = useLast(picking)
  const list = useRef<HTMLUListElement>(null)
  const shown = limit && !all ? ideas.slice(0, limit) : ideas
  useFlip(list, shown.map((i) => i.id).join())

  useEffect(() => {
    void loadIdeas()
  }, [])

  const add = async (e: FormEvent) => {
    e.preventDefault()
    const body = text.trim()
    if (!body) return
    setText('')
    try {
      await addIdea(body)
    } catch (err) {
      setText(body)
      toastError(errorText(err, 'Не сохранилось.'))
    }
  }

  return (
    <section className={`${s.backlog} vt-ground`} style={{ viewTransitionName: 'backlog', viewTransitionClass: 'card' } as CSSProperties} aria-labelledby="backlog-h">
      <h2 id="backlog-h">Без даты</h2>
      <form className={s.add} onSubmit={add}>
        <Plus size={18} aria-hidden />
        <input value={text} maxLength={500} placeholder="Записать, чтобы не забыть" aria-label="Новое дело без даты" aria-describedby="backlog-tip" enterKeyHint="done" onChange={(e) => setText(e.target.value)} />
        <p id="backlog-tip" className={s.tip}>
          Можно с меткой: «поменять резину #быт»
        </p>
      </form>
      {!loaded && !error ? <Skeleton height="2.5rem" /> : null}
      {error ? (
        <p className={s.empty}>
          {error}{' '}
          <Button look="quiet" onClick={() => void loadIdeas(true)}>
            Повторить
          </Button>
        </p>
      ) : null}
      <ul ref={list} className={s.list}>
        {shown.map((idea) => (
          <li
            key={idea.id}
            data-flip={idea.id}
            className={s.idea}
            data-card
            style={{ '--tone': toneVar(Number(idea.color_id) || 0) } as CSSProperties}
            draggable={draggable}
            onDragStart={(e: DragEvent) => {
              e.dataTransfer.setData(IDEA_MIME, idea.id)
              e.dataTransfer.setData('text/plain', idea.body)
              e.dataTransfer.effectAllowed = 'move'
            }}
          >
            <span className={s.body}>
              {idea.body}
              {idea.tag ? <span className={s.tag}>{idea.tag}</span> : null}
            </span>
            <span className={s.acts}>
              <IconButton
                label="Поставить в день"
                onClick={(e) => {
                  const r = e.currentTarget.getBoundingClientRect()
                  setPicking({ idea, anchor: { left: r.left, top: r.top, right: r.right, bottom: r.bottom } })
                }}
              >
                <CalendarPlus size={18} aria-hidden />
              </IconButton>
              <IconButton label="Удалить" onClick={(e) => removeIdea(idea, e.detail === 0)}>
                <X size={17} aria-hidden />
              </IconButton>
            </span>
          </li>
        ))}
      </ul>
      {limit && ideas.length > limit ? (
        <Button look="quiet" className={s.more} onClick={() => setAll((v) => !v)}>
          {all ? 'Свернуть' : `Ещё ${ideas.length - limit}`}
        </Button>
      ) : null}

      <Dialog open={Boolean(picking)} onClose={() => setPicking(null)} label="Когда сделать" anchor={picked?.anchor}>
        {picked ? <WhenPicker idea={picked.idea} onDone={() => setPicking(null)} /> : null}
      </Dialog>
    </section>
  )
}

function WhenPicker({ idea, onDone }: { idea: Idea; onDone: () => void }) {
  const today = new Date()
  const saturday = addDays(today, (6 - today.getDay() + 7) % 7 || 7)
  const put = (date: string) => {
    onDone()
    void scheduleIdea(idea, date)
  }
  return (
    <div className={s.when}>
      <h2>Когда сделать?</h2>
      <p>Время подберу сам — в свободное окно.</p>
      <div className={s.days}>
        <Button onClick={() => put(dayKey(today))}>Сегодня</Button>
        <Button onClick={() => put(dayKey(addDays(today, 1)))}>Завтра</Button>
        <Button onClick={() => put(dayKey(saturday))}>В субботу</Button>
        <label className={s.other}>
          Другой день
          <input
            type="date"
            min={dayKey(today)}
            onClick={(e) => {
              try {
                e.currentTarget.showPicker()
              } catch {
                /* откроется сам */
              }
            }}
            // С клавиатуры дата набирается по цифре, и первая же цифра года — это уже «0002 год».
            onChange={(e) => e.target.value >= dayKey(today) && put(e.target.value)}
          />
        </label>
      </div>
    </div>
  )
}
