import { useCallback, useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { tryText, type Draft, type Reason } from '../../features/capture/capture'
import { REASON_TEXT, complete } from '../../features/capture/draft'
import { usePreview } from '../../features/capture/usePreview'
import { flyFrom } from '../../motion/flip'
import { prefersReducedMotion } from '../../motion/spring'
import { SAMPLE, place, tomorrow, type Item } from './sample'

/** Одно показательное дело: набирается по кускам, чтобы было видно, как слова прошиваются по одному. */
const SHOW: [text: string, pause: number][] = [
  ['завтра', 420],
  [' в 15', 420],
  [' созвон с Аней', 260],
  [' на полчаса', 1100],
]
const KEYSTROKE = 46

/** Такое без ИИ не разложить — предлагаем войти. */
const NEEDS_AI = new Set<Reason>(['planning', 'recurring', 'relative', 'long'])

export type Note = { text: string; ai: boolean } | null

/** Живой образец на главной: тот же разбор, что и в приложении, но дела остаются на этой странице. */
export function useDemo() {
  const [text, setText] = useState('')
  const [items, setItems] = useState<Item[]>(SAMPLE)
  const [day, setDay] = useState(tomorrow)
  const [edits, setEdits] = useState<Record<number, Partial<Draft>>>({})
  const [note, setNote] = useState<Note>(null)
  /** Что посетитель добавил сам: эти слова встретят его в кармане после входа. */
  const [mine, setMine] = useState<{ said: string; tasks: number }[]>([])
  const [showing, setShowing] = useState(false)
  /** То же, но без ожидания перерисовки: нажатие и фокус приходят подряд. */
  const onAir = useRef(false)
  const air = (on: boolean) => {
    onAir.current = on
    setShowing(on)
  }
  const preview = usePreview(text, tryText)
  const drafts = (preview?.data.tasks ?? []).map((t, i) => complete(t, null, edits[i]))
  const paper = useRef<HTMLDivElement>(null)
  const known = useRef(items)
  const count = useRef(0)
  /** Прерывает показ: посетитель взялся за дело сам. */
  const stop = useRef(() => {})

  const land = useCallback((list: Draft[]) => {
    const rows = [...(paper.current?.querySelectorAll('[data-draft]') ?? [])].map((r) => r.getBoundingClientRect())
    const added: Item[] = []
    for (const d of list) {
      const item = place(d, known.current, `mine-${count.current++}`)
      known.current = [...known.current, item]
      added.push(item)
    }
    flushSync(() => {
      setItems(known.current)
      setDay(added[0].day!)
      setText('')
      setEdits({})
      setNote(null)
    })
    added.forEach((item, i) => {
      const el = document.querySelector<HTMLElement>(`[data-item="${item.id}"]`)
      const from = rows[Math.min(i, rows.length - 1)]
      if (el && from) void flyFrom(el, from, i * 80)
    })
  }, [])

  const sending = useRef(false)
  const submit = async () => {
    const said = text.trim()
    if (!said || showing || sending.current) return
    sending.current = true
    try {
      await add(said)
    } finally {
      sending.current = false
    }
  }

  const add = async (said: string) => {
    // Enter нажали раньше, чем приехал разбор последних букв.
    const fresh = preview?.of === text ? preview.data : await tryText(text, AbortSignal.timeout(6000)).catch(() => null)
    if (!fresh) return setNote({ text: 'Нет связи с сервером. Попробуйте ещё раз.', ai: false })
    if (NEEDS_AI.has(fresh.reason) || !fresh.tasks.length) return setNote({ text: REASON_TEXT[fresh.reason], ai: NEEDS_AI.has(fresh.reason) })
    setMine((m) => [...m, { said, tasks: fresh.tasks.length }])
    land(fresh.tasks.map((t, i) => complete(t, null, edits[i])))
  }

  const change = (next: string) => {
    stop.current()
    setText(next)
    setEdits({})
    setNote(null)
  }

  const edit = (i: number, c: Partial<Draft>) => {
    stop.current() // поправили дело из показа — дальше человек сам
    setEdits((e) => ({ ...e, [i]: { ...e[i], ...c } }))
  }

  /** Посетитель взялся за поле: показ прерывается, его текст убираем. */
  const takeOver = () => (onAir.current ? change('') : stop.current())

  // ── Показ: один раз, пока посетитель сам не взялся за дело ──
  const latest = useRef<Draft[]>([])
  latest.current = preview?.of === text ? drafts : []

  useEffect(() => {
    if (prefersReducedMotion()) return
    let live = true
    const timers: number[] = []
    const wait = (ms: number) => new Promise<void>((resolve) => timers.push(window.setTimeout(resolve, ms)))
    stop.current = () => {
      live = false
      timers.forEach((t) => window.clearTimeout(t))
      air(false)
    }
    const run = async () => {
      await wait(1100)
      if (!live || document.visibilityState !== 'visible') return
      air(true)
      let typed = ''
      for (const [chunk, pause] of SHOW) {
        for (const ch of chunk) {
          typed += ch
          setText(typed)
          await wait(KEYSTROKE)
        }
        await wait(pause)
      }
      // Разбор не приехал (сервер недоступен) — просто убираем текст, показывать нечего.
      if (latest.current.length) land(latest.current)
      else setText('')
      air(false)
    }
    void run()
    return () => stop.current()
  }, [land])

  return { text, change, preview, drafts, edit, note, submit, items, day, mine, showing, paper, takeOver }
}
