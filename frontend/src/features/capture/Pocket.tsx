import { ArrowUp, Bookmark, CalendarDays, Inbox, Mic, Plus, Sparkles, Sun, UsersRound, X } from 'lucide-react'
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { ApiError, errorText } from '../../api/client'
import { NavTab } from '../../app/nav'
import { flyFrom } from '../../motion/flip'
import { prefersReducedMotion } from '../../motion/spring'
import { useStore } from '../../lib/store'
import { dayMonth, fromKey, plural, relativeDay } from '../../lib/dates'
import { Avatar, Button, IconButton, Spinner, cx } from '../../ui'
import { toast, toastError } from '../../ui/toast'
import { addIdeas } from '../backlog/store'
import { discard, short } from '../calendar/actions'
import { insertEvents } from '../calendar/store'
import { nameOf, useUser } from '../session/session'
import { createTasks, parseText, planWithAi, type Draft, type Outcome, type Parsed, type Stage } from './capture'
import { DoneTabs } from './DoneTabs'
import { DraftRow, RemoveButton } from './DraftRow'
import rows from './DraftRow.module.css'
import { REASON_TEXT, complete, meaning } from './draft'
import { PhraseInput } from './PhraseInput'
import { closePocket, dropSlot, openPocket, pocket, setPocketText } from './pocketStore'
import { removeTemplate, saveTemplate, templates } from './templates'
import { canDictate, useDictation } from './useDictation'
import { useKeyboardInset, useRise } from './usePaper'
import { usePreview } from './usePreview'
import s from './Pocket.module.css'

/** Причины, при которых ИИ не поможет: сначала нужно дописать или сделать иначе. */
const NOT_FOR_AI = new Set(['no_title', 'question', 'edit', 'empty', 'number'])

const EXAMPLES = ['завтра в 15 созвон с Аней на полчаса', 'купить молоко вечером', 'в пятницу с 10 до 12 воркшоп']

type Busy = false | 'quick' | 'ai'
/** removed — убранное дело помнит своё название: на том же месте может оказаться другое, и оно не должно пропасть. */
type Edit = Partial<Draft> | { removed: string }
type Edits = Record<number, Edit>
const isRemoved = (e: Edit | undefined, t: Draft): boolean => Boolean(e && 'removed' in e && e.removed === t.title)
const changes = (e: Edit | undefined): Partial<Draft> | undefined => (e && !('removed' in e) ? e : undefined)
const NO_EDITS: Edits = {}
const isPhone = () => window.matchMedia('(max-width: 760px)').matches
/** Отправка в пути. hidden — листок убрали, но дела всё равно встанут на места. */
type Job = { sent: string; hidden: boolean; abort: AbortController; how: Exclude<Busy, false> }

export function Pocket({ pending }: { pending: number }) {
  const { open, text, slot, call } = useStore(pocket)
  const [voice] = useState(canDictate)
  const navigate = useNavigate()
  const location = useLocation()
  const quota = useUser()?.smart_tasks_today
  const [focused, setFocused] = useState(false)
  /** Дела только что улетели на места: листок убран, пока человек не начнёт писать снова. */
  const [spent, setSpent] = useState(false)
  /** Правки руками и то, к какому смыслу фразы они относятся: «завтра в 18» отменяет правку, сделанную для «завтра в 15». */
  const [edited, setEdited] = useState<{ of: string; map: Edits }>({ of: '', map: NO_EDITS })
  const [busy, setBusy] = useState<Busy>(false)
  const [stage, setStage] = useState<Stage>('')
  const [error, setError] = useState<{ text: string; code: string } | null>(null)
  const input = useRef<HTMLTextAreaElement>(null)
  const paper = useRef<HTMLDivElement>(null)
  const root = useRef<HTMLDivElement>(null)
  const job = useRef<Job | null>(null)
  /** Последнее нажатие пришлось на карман. Safari не даёт кнопкам фокус, и по одному фокусу этого не узнать. */
  const inside = useRef(false)
  /** Метка отправки: живёт, пока дела не изменились, — повтор после обрыва связи не создаст их второй раз. */
  const attempt = useRef<string | null>(null)
  const preview = usePreview(text)
  const parsed = preview?.data ?? null
  const sense = useMemo(() => meaning(parsed?.tasks ?? []), [parsed])
  const edits = edited.of === sense ? edited.map : NO_EDITS
  const edit = (index: number, change: Edit) =>
    setEdited(({ of, map }) => {
      const now = of === sense ? map : NO_EDITS
      const old = now[index]
      return { of: sense, map: { ...now, [index]: 'removed' in change ? change : { ...changes(old), ...change } } }
    })

  const drafts = useMemo(
    () =>
      (parsed?.tasks ?? []).flatMap((t, index) => {
        return isRemoved(edits[index], t) ? [] : [{ index, draft: complete(t, slot, changes(edits[index])) }]
      }),
    [parsed, edits, slot],
  )
  // Правка времени руками снимает сомнения разбора.
  const settled = (parsed?.reason === 'unclear' || parsed?.reason === 'number') && drafts.length > 0 && drafts.every(({ index }) => edits[index])
  const ready = Boolean(parsed && (parsed.ready || settled) && drafts.length)
  const forAi = Boolean(parsed && !ready && !NOT_FOR_AI.has(parsed.reason))

  /** Убирает отправленное. То, что успели дописать следом, остаётся. Возвращает этот остаток. */
  const settle = useCallback((sent: string) => {
    const now = pocket.get().text
    const rest = now.startsWith(sent) ? now.slice(sent.length).trimStart() : now
    setPocketText(rest)
    dropSlot()
    setEdited({ of: '', map: NO_EDITS })
    setError(null)
    return rest
  }, [])

  /** ИИ продолжает без листка: поле свободно для следующего дела. Возвращает то, что успели дописать. */
  const toBackground = useCallback((): string => {
    const j = job.current
    if (j?.how !== 'ai') return pocket.get().text
    j.hidden = true
    job.current = null
    setBusy(false)
    setStage('')
    toast('Раскладываю дальше. Дела встанут на места сами.')
    return settle(j.sent)
  }, [settle])

  // ── Голос ──
  /** Что было в поле до записи: сказанное дописывается, а не стирает набранное. */
  const typed = useRef('')
  const { listening, start: listen, finish: stopListening, cancel: dropVoice } = useDictation(
    (said) => {
      setPocketText([typed.current, said].filter(Boolean).join(' '))
      setError(null)
      setSpent(false)
    },
    (trouble) => toastError(trouble),
  )
  const dictate = () => {
    if (listening) return stopListening()
    typed.current = toBackground().trim()
    setSpent(false)
    setFocused(true)
    // На телефоне клавиатура только мешала бы; на компьютере фокус остаётся в поле, чтобы закончить клавишей Enter.
    if (isPhone()) input.current?.blur()
    else input.current?.focus({ preventScroll: true })
    listen()
  }

  const close = useCallback(() => {
    dropVoice()
    toBackground() // скрыть — не значит отменить
    input.current?.blur()
    setFocused(false)
    closePocket()
  }, [toBackground, dropVoice])

  // Вышли из аккаунта — ждать ответа незачем.
  useEffect(() => () => job.current?.abort.abort(), [])

  useEffect(() => {
    if (!focused && !open) return
    const onDown = (e: PointerEvent) => {
      const on = e.target as Element
      inside.current = Boolean(root.current?.contains(on))
      if (inside.current || on.closest('dialog, [role="region"]')) return
      setFocused(false)
      // На телефоне карман закрывает затемнение, и только по отпусканию: иначе касание дотянется до дела под ним.
      if (!isPhone()) closePocket()
    }
    const onEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !document.querySelector('dialog[open]')) close()
    }
    document.addEventListener('pointerdown', onDown, true)
    window.addEventListener('keydown', onEscape)
    return () => {
      document.removeEventListener('pointerdown', onDown, true)
      window.removeEventListener('keydown', onEscape)
    }
  }, [focused, open, close])

  // Ушли на другой экран — листок остался бы висеть над ним.
  const path = useRef(location.pathname)
  useEffect(() => {
    if (path.current === location.pathname) return
    path.current = location.pathname
    closePocket()
  }, [location.pathname])

  // ── Открытие с любого экрана ──
  useLayoutEffect(() => {
    if (call === 0) return
    setSpent(false)
    input.current?.focus({ preventScroll: true })
  }, [call])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const typing = (e.target as HTMLElement | null)?.closest?.('input, textarea, select, [contenteditable], dialog')
      const combo = (e.metaKey || e.ctrlKey) && e.code === 'KeyK'
      // По коду клавиши, а не по букве: на русской раскладке «N» — это «Т».
      if (combo || (!typing && !e.metaKey && !e.ctrlKey && !e.altKey && (e.code === 'KeyN' || e.key === '/'))) {
        e.preventDefault()
        openPocket()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (new URLSearchParams(location.search).has('add')) {
      navigate(location.pathname, { replace: true })
      openPocket()
    }
  }, [location, navigate])

  useEffect(() => {
    attempt.current = null
  }, [text, edited, slot])

  // ── Добавление ──
  const land = (out: Outcome, from: DOMRect[]) => {
    const made = insertEvents(out.events)
    requestAnimationFrame(() => {
      const missing = made.filter((e, i) => {
        const el = document.querySelector<HTMLElement>(`[data-event="${CSS.escape(e.id)}"]`)
        if (!el) return true
        const r = el.getBoundingClientRect()
        if (r.top < 0 || r.bottom > window.innerHeight) el.scrollIntoView({ block: 'center', behavior: prefersReducedMotion() ? 'auto' : 'smooth' })
        void flyFrom(el, from[Math.min(i, from.length - 1)] ?? r, i * 70)
        return false
      })
      const first = out.tasks.find((t) => t.event) ?? out.tasks[0]
      const when = first ? `${relativeDay(fromKey(first.date))}${first.time ? `, ${first.time}` : ''}` : ''
      const name = made.length === 1 ? `«${short(first.title)}» — ${when}` : `Добавлено: ${plural(made.length, 'дело', 'дела', 'дел')}, первое ${when}`
      const note = first?.clash && made.length === 1 ? `${name}. В это же время — «${short(first.clash, 24)}»` : name
      toast(
        note,
        missing.length
          ? { action: { label: 'Показать', run: () => navigate(`/calendar?day=${first.date}`) } }
          : { action: { label: 'Отменить', run: () => void discard(made) } },
      )
      if (out.failed) toastError(`Не записались в календарь: ${plural(out.failed, 'дело', 'дела', 'дел')}. Добавьте их ещё раз.`)
      if (out.unchecked) toastError('Google не показал занятость. Проверьте, не легли ли дела поверх других.')
      if (out.skipped?.length) {
        // Терять их молча нельзя: остаются в поле, и добавить их со временем можно без лимита.
        openPocket({ text: [pocket.get().text, ...out.skipped].filter(Boolean).join('\n') })
        toastError(`Лимит ИИ на сегодня закончился. ${out.skipped.length > 1 ? 'Остальные дела' : 'Последнее дело'} — в поле ввода: допишите время и добавьте.`)
      }
    })
  }

  const run = async (how: Exclude<Busy, false>, work: (j: Job) => Promise<Outcome>) => {
    const j: Job = { sent: text, hidden: false, abort: new AbortController(), how }
    job.current = j
    setBusy(how)
    setError(null)
    try {
      const out = await work(j)
      if (j.hidden) return land(out, [])
      job.current = null
      const lines = [...(paper.current?.querySelectorAll<HTMLElement>('[data-draft]') ?? [])]
      const from = lines.length ? lines.map((r) => r.getBoundingClientRect()) : paper.current ? [paper.current.getBoundingClientRect()] : []
      let rest = ''
      flushSync(() => {
        rest = settle(j.sent)
        setSpent(!rest)
      })
      if (!rest && isPhone()) close()
      land(out, from)
    } catch (e) {
      if (j.abort.signal.aborted) return
      if (j.hidden) {
        // Листка уже нет, а текст терять нельзя: возвращаем его в поле.
        setPocketText([pocket.get().text, j.sent].filter(Boolean).join('\n'))
        toastError(errorText(e))
        return
      }
      setError({ text: errorText(e), code: e instanceof ApiError ? e.code : '' })
      if (!pocket.get().open && !root.current?.contains(document.activeElement)) toastError(errorText(e))
    } finally {
      if (!j.hidden) {
        if (job.current === j) job.current = null
        setBusy(false)
        setStage('')
      }
    }
  }

  const submit = async (how: 'auto' | 'ai' | 'as-is' = 'auto') => {
    if (busy || !text.trim()) return
    dropVoice() // отправили — запоздалое слово не должно вернуться в поле
    // Enter могли нажать раньше, чем приехала подсказка для последних букв.
    let fresh: Parsed | null = preview?.of === text ? parsed : null
    if (!fresh && how !== 'ai') {
      setBusy('quick')
      try {
        fresh = await parseText(text, AbortSignal.timeout(8000))
      } catch (e) {
        // Не разобрали из-за связи — это не повод тратить попытку ИИ.
        setError({ text: e instanceof ApiError ? errorText(e) : 'Сервер не ответил. Попробуйте ещё раз.', code: '' })
        return
      } finally {
        setBusy(false)
      }
    }
    if (how === 'auto' && fresh && NOT_FOR_AI.has(fresh.reason)) {
      setError({ text: REASON_TEXT[fresh.reason], code: fresh.reason })
      return
    }
    const mine = fresh && edited.of === meaning(fresh.tasks) ? edited.map : NO_EDITS
    const tasks = (fresh?.tasks ?? []).flatMap((t, i) => (isRemoved(mine[i], t) ? [] : [complete(t, slot, changes(mine[i]))]))
    const sure = fresh?.ready || (fresh === parsed && settled)
    if (tasks.length && (how === 'as-is' || (how === 'auto' && sure))) return run('quick', () => createTasks(tasks, (attempt.current ??= crypto.randomUUID())))
    // Модель не видит, на какой день нажали в календаре: говорим ей словами, если человек не назвал другой.
    const named = (fresh ?? parsed)?.tasks.some((t) => (t.date && !t.day_guess) || t.until)
    const asked = slot && !named ? `${dayMonth(fromKey(slot.date))}${slot.time ? ` в ${slot.time}` : ''}: ${text.trim()}` : text.trim()
    return run('ai', (j) => planWithAi(asked, (st) => j.hidden || setStage(st), j.abort.signal))
  }

  const postpone = async () => {
    const sent = text
    setBusy('quick')
    try {
      await addIdeas(drafts.map(({ draft }) => draft.title))
      settle(sent)
      toast(drafts.length > 1 ? 'Отложено без даты' : `«${short(drafts[0].draft.title)}» отложено без даты`)
    } catch (e) {
      setError({ text: errorText(e), code: '' })
    } finally {
      setBusy(false)
    }
  }

  const active = open || focused
  const showPaper = active && !spent && (busy === 'ai' || Boolean(error) || drafts.length > 0 || Boolean(parsed && parsed.reason !== 'empty') || !text)
  useRise(paper, `${listening}-${drafts.length}-${busy}-${Boolean(error)}-${showPaper}-${parsed?.reason}`)
  const kb = useKeyboardInset(active)

  let content: ReactNode
  if (busy === 'ai') content = <Stages stage={stage} onCancel={close} />
  else if (!text && listening)
    content = (
      <p className={s.hearing}>
        Говорите, как сказали бы человеку: <b>завтра в три созвон с Аней на полчаса</b>
        <small>Речь распознаёт браузер, звук к нам не попадает.</small>
      </p>
    )
  else if (!text) content = <Starters onPick={(t) => { setPocketText(t); input.current?.focus() }} />
  else
    content = (
      <>
        {drafts.length ? (
          <ul className={rows.list}>
            {drafts.map(({ index, draft }) => (
              <DraftRow
                key={index}
                draft={draft}
                onEdit={(change) => edit(index, change)}
                onRemove={drafts.length > 1 ? () => edit(index, { removed: draft.title }) : undefined}
              />
            ))}
          </ul>
        ) : null}
        {parsed?.ask && !ready ? <AskNumber key={error ? 'again' : 'first'} text={text} ask={parsed.ask} onAnswer={(next) => { setPocketText(next); setError(null); input.current?.focus() }} onPlain={() => void submit('as-is')} busy={Boolean(busy)} /> : null}
        <div className={s.foot}>
          <p className={cx(s.note, error && s.noteError)} role={error ? 'alert' : undefined}>
            {error && !parsed?.ask ? error.text : ready || parsed?.ask ? '' : REASON_TEXT[parsed?.reason ?? '']}
            {error?.code === 'google_not_linked' || error?.code === 'google_access' ? (
              <>
                {' '}
                <Link to="/profile#calendar" onClick={close}>
                  Подключить
                </Link>
              </>
            ) : null}
          </p>
          <div className={s.actions}>
            {drafts.length && drafts.every(({ draft }) => !draft.date && !draft.until) ? (
              <Button look="quiet" onClick={() => void postpone()} disabled={Boolean(busy)}>
                <Inbox size={16} aria-hidden />
                Без даты
              </Button>
            ) : null}
            {forAi && drafts.length ? (
              <Button look="quiet" onClick={() => void submit('as-is')} disabled={Boolean(busy)}>
                Добавить как есть
              </Button>
            ) : null}
            {ready ? (
              <Button look="quiet" onClick={() => void submit('ai')} disabled={Boolean(busy) || quotaLeft(quota) === 0} title={quotaTitle(quota)}>
                <Sparkles size={16} aria-hidden />
                Разложить с ИИ
              </Button>
            ) : null}
            <IconButton label="Сохранить текст как шаблон" onClick={() => toast(saveTemplate(text) ? 'Шаблон сохранён. Он появится, когда поле пустое.' : 'Такой шаблон уже есть.')}>
              <Bookmark size={16} aria-hidden />
            </IconButton>
          </div>
        </div>
      </>
    )

  // Уезжающий листок не должен опустеть раньше, чем скроется.
  const shown = useRef<ReactNode>(null)
  if (showPaper) shown.current = content

  return (
    <>
      <div className={s.scrim} data-on={open || undefined} onClick={close} aria-hidden />
      <div
        ref={root}
        className={s.pocket}
        data-open={open || undefined}
        data-active={active || undefined}
        style={{ '--kb': `${kb}px` } as CSSProperties}
        onBlur={(e) => {
          const to = e.relatedTarget as Node | null
          // Фокус ушёл на листок или пропал из-за нажатия на его кнопку — карман остаётся открытым.
          if (to ? !e.currentTarget.contains(to) : !inside.current && !e.currentTarget.contains(document.activeElement)) setFocused(false)
        }}
      >
        <div
          ref={paper}
          className={s.paper}
          data-paper
          data-up={showPaper || undefined}
          data-spent={spent || undefined}
          // Нажатие на листок не должно уводить фокус из поля: иначе на телефоне прыгнет клавиатура.
          onPointerDown={(e) => {
            if (!(e.target as HTMLElement).closest('input, select, button, a')) e.preventDefault()
          }}
          aria-live="polite"
        >
          {shown.current}
        </div>

        <DoneTabs />
        <div className={s.dock} data-pocket>
          <nav className={s.tabs} aria-label="Разделы">
            <NavTab to="/app" icon={<Sun size={22} aria-hidden />} label="Сегодня" />
            <NavTab to="/calendar" icon={<CalendarDays size={22} aria-hidden />} label="Календарь" />
            <button
              type="button"
              className={s.plus}
              aria-label="Добавить дело"
              onClick={() => {
                flushSync(() => openPocket())
                input.current?.focus() // в том же касании, иначе iPhone не покажет клавиатуру
              }}
            >
              <Plus size={26} strokeWidth={2.4} aria-hidden />
            </button>
            <NavTab to="/spaces" icon={<UsersRound size={22} aria-hidden />} label="Вместе" badge={pending} />
            <NavTab to="/profile" icon={<ProfileGlyph />} label="Профиль" />
          </nav>

          <form
            className={s.composer}
            onSubmit={(e) => {
              e.preventDefault()
              void submit()
            }}
          >
            {slot ? (
              <button type="button" className={s.slot} onClick={dropSlot} aria-label="Убрать день и время">
                {relativeDay(fromKey(slot.date))}
                {slot.time ? `, ${slot.time}` : ''}
                <X size={14} aria-hidden />
              </button>
            ) : (
              <Plus size={20} className={s.lead} aria-hidden />
            )}
            <PhraseInput
              ref={input}
              value={text}
              preview={preview}
              maxLength={4000}
              placeholder={listening ? 'Слушаю…' : 'Что нужно сделать?'}
              aria-label="Новое дело: напишите обычными словами, что и когда"
              onChange={(next) => {
                dropVoice() // взялись править руками
                setPocketText(next)
                // Пишут следующее дело, пока ИИ раскладывает прошлое, — не заставляем ждать.
                if (job.current?.how === 'ai') toBackground()
                setError(null)
                setSpent(false)
              }}
              onSubmit={() => void submit()}
              onFocus={() => {
                setFocused(true)
                setSpent(false)
              }}
            />
            {voice ? (
              <button
                type="button"
                className={s.mic}
                data-on={listening || undefined}
                data-extra={(text.trim() && !listening) || undefined}
                aria-pressed={listening}
                aria-label={listening ? 'Закончить диктовку' : 'Продиктовать дело'}
                title={listening ? 'Закончить' : 'Продиктовать'}
                onClick={dictate}
              >
                <Mic size={20} strokeWidth={2.2} aria-hidden />
              </button>
            ) : null}
            {text.trim() ? (
              <button type="submit" className={s.send} data-ai={forAi || undefined} disabled={Boolean(busy)} aria-busy={Boolean(busy) || undefined}>
                {busy ? <Spinner size={18} /> : forAi ? <Sparkles size={18} aria-hidden /> : <ArrowUp size={18} strokeWidth={2.6} aria-hidden />}
                <span>{forAi ? 'Разложить' : drafts.length > 1 ? `Добавить ${drafts.length}` : 'Добавить'}</span>
              </button>
            ) : (
              <kbd className={s.key} aria-hidden>
                N
              </kbd>
            )}
          </form>
        </div>
      </div>
    </>
  )
}

const quotaLeft = (q: { used: number; limit: number } | undefined) => (q ? Math.max(0, q.limit - q.used) : 1)

function quotaTitle(q: { used: number; limit: number } | undefined): string | undefined {
  if (!q) return undefined
  const left = quotaLeft(q)
  return left ? `Сегодня ИИ может разложить ещё ${plural(left, 'дело', 'дела', 'дел')}` : 'Лимит ИИ на сегодня исчерпан'
}

// ─── Листок ────────────────────────────────────────────────────────────────

const STAGES: { id: Stage; text: string }[] = [
  { id: 'reading', text: 'Смотрю, что уже занято' },
  { id: 'thinking', text: 'Раскладываю дела' },
  { id: 'saving', text: 'Записываю в календарь' },
]

function Stages({ stage, onCancel }: { stage: Stage; onCancel: () => void }) {
  const at = Math.max(0, STAGES.findIndex((x) => x.id === stage))
  return (
    <div className={s.stages}>
      <ol>
        {STAGES.map((x, i) => (
          <li key={x.id} data-state={i < at ? 'done' : i === at ? 'now' : 'next'}>
            {x.text}
          </li>
        ))}
      </ol>
      <Button look="quiet" onClick={onCancel}>
        Скрыть
      </Button>
    </div>
  )
}

/** «Ужин 19» — девятнадцатое или семь вечера? Ответ дописывается прямо в фразу: видно, как сказать сразу. */
function AskNumber({ text, ask, onAnswer, onPlain, busy }: { text: string; ask: NonNullable<Parsed['ask']>; onAnswer: (text: string) => void; onPlain: () => void; busy: boolean }) {
  const n = text.slice(ask.from, ask.to)
  const hour = Number(n) < 24
  return (
    <div className={s.ask} role="group" aria-label={`Что значит ${n}`}>
      <p>
        <b>{n}</b> это
      </p>
      {/* Первым — более вероятное: «ужин 19» чаще про семь вечера, а «купить подарки 30» часом быть не может */}
      {hour ? (
        <Button look="primary" onClick={() => onAnswer(`${text.slice(0, ask.from)}в ${text.slice(ask.from)}`)}>
          {plural(Number(n), 'час', 'часа', 'часов')}
        </Button>
      ) : null}
      <Button look={hour ? 'soft' : 'primary'} onClick={() => onAnswer(`${text.slice(0, ask.to)} числа${text.slice(ask.to)}`)}>
        {dayMonth(fromKey(ask.date))}
      </Button>
      <Button onClick={onPlain} disabled={busy}>
        просто число
      </Button>
    </div>
  )
}

function Starters({ onPick }: { onPick: (text: string) => void }) {
  const saved = useStore(templates)
  return (
    <div className={s.starters}>
      <p>{saved.length ? 'Ваши шаблоны' : 'Пишите как есть — день, время и длительность пойму сам'}</p>
      <ul>
        {saved.length
          ? saved.slice(0, 6).map((t) => (
              <li key={t.id}>
                <button type="button" className={s.starter} onClick={() => onPick(t.text)}>
                  {t.label}
                </button>
                <RemoveButton label={`Удалить шаблон «${t.label}»`} onClick={() => removeTemplate(t.id)} />
              </li>
            ))
          : EXAMPLES.map((t) => (
              <li key={t}>
                <button type="button" className={s.starter} onClick={() => onPick(t)}>
                  {t}
                </button>
              </li>
            ))}
      </ul>
    </div>
  )
}

function ProfileGlyph() {
  const user = useUser()
  return <Avatar name={nameOf(user)} src={user?.avatar_url} size={24} />
}
