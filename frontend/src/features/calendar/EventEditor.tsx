import { Check, Target, Trash2, Undo2 } from 'lucide-react'
import { useEffect, useRef, useState, type CSSProperties, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { DAY, MINUTE, addDays, atMinute, clock, clockOf, dayKey, fromKey, longDate } from '../../lib/dates'
import { createStore, useStore } from '../../lib/store'
import { stash } from '../../motion/pocket'
import { morph } from '../../motion/viewTransition'
import { Avatar, Button, cx, uiStyles } from '../../ui'
import { Dialog, type Anchor } from '../../ui/Dialog'
import { radioKeys } from '../../ui/radioKeys'
import { focusOn } from '../focus/pomodoro'
import { moveEvent, removeEvent, setDone, updateEvent } from './actions'
import { isGhost, toneVar, type CalEvent } from './event'
import { useEvent } from './store'
import s from './EventEditor.module.css'

type Editing = { id: string; anchor: Anchor | null } | null
const editing = createStore<Editing>(null)

const OPENED = 'dialog[data-morphs]'
const cardOf = (id: string) => document.querySelector(`[data-event="${CSS.escape(id)}"]`)

/** Открыть дело. el — на что нажали: карточка раскроется на своём месте. */
export function editEvent(id: string, el: HTMLElement | null) {
  const r = el?.getBoundingClientRect()
  const anchor = r ? { left: r.left, top: r.top, right: r.right, bottom: r.bottom } : null
  void morph(
    () => el,
    () => {
      el?.setAttribute('data-lifted', '')
      editing.set({ id, anchor })
    },
    () => document.querySelector(OPENED),
  )
}

const putDown = () => {
  document.querySelectorAll('[data-lifted]').forEach((el) => el.removeAttribute('data-lifted'))
  editing.set(null)
}

/** Карточка складывается обратно туда, где лежит сейчас. */
function close() {
  const id = editing.get()?.id
  if (id) void morph(() => document.querySelector(OPENED), putDown, () => cardOf(id))
}

/** Сделано: раскрытая карточка уходит прямо в карман, а не возвращается в день. */
function pocketIt() {
  const card = document.querySelector<HTMLElement>(`${OPENED} form`)
  if (card) stash(card)
  putDown()
}

/** Одно окно дела на всё приложение. */
export function EventEditor() {
  const target = useStore(editing)
  const live = useEvent(target?.id ?? null)
  // Пока окно закрывается, показываем последнее состояние, а не пустоту.
  const last = useRef<{ event: CalEvent; anchor: Anchor | null } | null>(null)
  if (live && target) last.current = { event: live, anchor: target.anchor }
  const open = Boolean(target && live)
  /** Закрыли по Esc — правки не сохраняем. */
  const escaped = useRef(false)
  if (open) escaped.current = false
  // Дело пропало (удалили в Google): забываем о нём, иначе окно откроется само, когда оно снова найдётся.
  useEffect(() => {
    if (target && !live) putDown()
  }, [target, live])
  if (!last.current) return null
  const { event, anchor } = last.current
  return (
    <Dialog
      open={open}
      onClose={(how) => {
        escaped.current = how === 'escape'
        close()
      }}
      label={`Дело «${event.title}»`}
      anchor={anchor}
      morphs
    >
      <Editor key={event.id} event={event} open={open} escaped={escaped} />
    </Dialog>
  )
}

const TONES = [
  { tone: 11, name: 'Красный' },
  { tone: 6, name: 'Оранжевый' },
  { tone: 5, name: 'Жёлтый' },
  { tone: 10, name: 'Зелёный' },
  { tone: 7, name: 'Голубой' },
  { tone: 9, name: 'Синий' },
  { tone: 3, name: 'Фиолетовый' },
  { tone: 8, name: 'Серый' },
]

type EditorProps = { event: CalEvent; open: boolean; escaped: { current: boolean } }

function Editor({ event: e, open, escaped }: EditorProps) {
  const ghost = isGhost(e)
  /** Каким дело было при открытии. Сравниваем с ним, а не с текущим: что человек не трогал, то и не меняем. */
  const [was] = useState(() => ({ event: e, day: dayKey(e.start), from: e.allDay ? '' : clock(e.start), to: e.allDay ? '' : clock(e.end) }))
  const [title, setTitle] = useState(e.title)
  const [day, setDay] = useState(was.day)
  const [from, setFrom] = useState(was.from)
  const [to, setTo] = useState(was.to)
  const [toEdited, setToEdited] = useState(false)
  const long = was.event.allDay ? 60 * MINUTE : was.event.end.getTime() - was.event.start.getTime()

  const renamed = title.trim() !== '' && title.trim() !== was.event.title
  const shifted = day !== was.day // дело на весь день переезжает целиком
  const moved = Boolean(from && day) && (shifted || from !== was.from || to !== was.to)
  const dirty = !ghost && (moved || renamed || shifted)

  const times = () => {
    const d = fromKey(day)
    // Время не трогали — оставляем как есть, с секундами.
    const s0 = was.event.start
    const start = from === was.from ? new Date(d.getFullYear(), d.getMonth(), d.getDate(), s0.getHours(), s0.getMinutes(), s0.getSeconds()) : atMinute(d, toMinutes(from))
    // Конец не меняли — сохраняем длину, даже если дело идёт двое суток. Конец раньше начала — дело за полночь.
    const end = toEdited && to ? atMinute(d, toMinutes(to) + (toMinutes(to) <= toMinutes(from) ? 24 * 60 : 0)) : new Date(start.getTime() + long)
    return { start, end }
  }
  const save = () => {
    if (!dirty) return
    const name = renamed ? title.trim() : undefined
    if (moved) {
      const { start, end } = times()
      if (renamed) void updateEvent(e, { title: name, start, end })
      else void moveEvent(e, start, end)
      return
    }
    const days = Math.max(1, Math.round((was.event.end.getTime() - was.event.start.getTime()) / DAY))
    void updateEvent(e, { title: name, ...(shifted ? { day, endDay: dayKey(addDays(fromKey(day), days)) } : {}) })
  }
  // Нажали мимо окна — правки не теряются; Esc — отказ от них.
  const pending = useRef(save)
  pending.current = save
  useEffect(() => {
    if (!open && !escaped.current) pending.current()
  }, [open, escaped])

  const submit = (ev: FormEvent) => {
    ev.preventDefault()
    close()
  }

  return (
    <form className={s.editor} data-card="full" onSubmit={submit} style={{ '--tone': toneVar(e.tone) } as CSSProperties}>
      <textarea
        className={s.title}
        value={title}
        rows={1}
        maxLength={200}
        readOnly={ghost}
        aria-label="Название"
        onChange={(ev) => setTitle(ev.target.value.replace(/\n/g, ' '))}
        onKeyDown={(ev) => {
          if (ev.key === 'Enter') {
            ev.preventDefault()
            close()
          }
        }}
      />

      {ghost ? (
        <p className={s.when}>
          {longDate(e.start)}, {clock(e.start)}–{clock(e.end)}
        </p>
      ) : (
        <div className={s.fields}>
          <input type="date" className={cx(uiStyles.input, s.date)} aria-label="День" value={day} onChange={(ev) => ev.target.value && setDay(ev.target.value)} />
          <input
            type="time"
            className={uiStyles.input}
            aria-label="Начало"
            step={300}
            value={from}
            onChange={(ev) => {
              const next = ev.target.value
              setFrom(next)
              // Сдвинули начало — конец едет следом, длительность не меняется.
              if (next) setTo(clockOf((toMinutes(next) + (toEdited && from && to ? span(from, to) : Math.round(long / MINUTE))) % (24 * 60)))
            }}
          />
          <span aria-hidden>–</span>
          <input type="time" className={uiStyles.input} aria-label="Конец" step={300} value={to} onChange={(ev) => { setTo(ev.target.value); setToEdited(true) }} />
        </div>
      )}
      {e.recurring ? <p className={s.note}>Повторяющееся дело: изменится только этот день.</p> : null}

      {e.space ? (
        <p className={s.space}>
          <Avatar name={e.space.author} src={e.space.avatar} size={24} />
          <span>
            От {e.space.author},{' '}
            <Link to={`/spaces/${e.space.spaceId}`} onClick={close}>
              {e.space.spaceName}
            </Link>
          </span>
        </p>
      ) : null}

      {ghost ? (
        <p className={s.note}>Предложение принято, но в календаре его ещё нет. Откройте пространство и нажмите «В календарь».</p>
      ) : (
        <>
          <div className={s.tones} role="radiogroup" aria-label="Цвет" onKeyDown={(ev) => radioKeys(ev, false)}>
            {TONES.map(({ tone, name }, i) => (
              <button
                key={tone}
                type="button"
                role="radio"
                aria-checked={e.tone === tone}
                tabIndex={e.tone === tone || (i === 0 && !TONES.some((t) => t.tone === e.tone)) ? 0 : -1}
                aria-label={name}
                title={name}
                className={s.tone}
                style={{ '--c': toneVar(tone) } as CSSProperties}
                onClick={() => void updateEvent(e, { tone })}
              />
            ))}
          </div>
          <div className={s.actions}>
            {dirty ? (
              <Button look="primary" type="submit">
                Сохранить
              </Button>
            ) : (
              <Button
                look={e.done ? 'soft' : 'primary'}
                onClick={(ev) => {
                  const r = ev.currentTarget.getBoundingClientRect()
                  if (e.done) close()
                  else pocketIt()
                  void setDone(e, !e.done, { x: r.left + r.width / 2, y: r.top })
                }}
              >
                {e.done ? <Undo2 size={16} aria-hidden /> : <Check size={16} strokeWidth={2.6} aria-hidden />}
                {e.done ? 'Вернуть в дела' : 'Сделано'}
              </Button>
            )}
            {!e.done && !dirty && !e.isBreak ? (
              <Button
                onClick={() => {
                  focusOn(e.title)
                  close()
                }}
              >
                <Target size={16} aria-hidden />
                Фокус
              </Button>
            ) : null}
            <Button
              look="danger"
              className={s.remove}
              aria-label="Удалить"
              title="Удалить"
              onClick={(ev) => {
                escaped.current = true // удаляем — несохранённые правки уже ни к чему
                close()
                removeEvent(e, ev.detail === 0)
              }}
            >
              <Trash2 size={17} aria-hidden />
            </Button>
          </div>
        </>
      )}
    </form>
  )
}

const toMinutes = (hhmm: string) => {
  const [h, m] = hhmm.split(':').map(Number)
  return h * 60 + m
}

const span = (from: string, to: string) => (toMinutes(to) - toMinutes(from) + 24 * 60) % (24 * 60) || 60
