import { ArrowUp, Plus } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import { Washes } from '../app/Washes'
import { AppLink, useGo } from '../app/nav'
import { toneVar } from '../features/calendar/event'
import { DraftRow } from '../features/capture/DraftRow'
import rows from '../features/capture/DraftRow.module.css'
import { PhraseInput } from '../features/capture/PhraseInput'
import p from '../features/capture/Pocket.module.css'
import { setPocketText } from '../features/capture/pocketStore'
import { useKeyboardInset, useRise } from '../features/capture/usePaper'
import slip from '../features/spaces/Slip.module.css'
import { duration, longDate, fromKey } from '../lib/dates'
import { leave, useFlip } from '../motion/flip'
import { deal } from '../motion/pocket'
import { Avatar, Button, cx } from '../ui'
import { Check } from '../ui/Check'
import { PublicHeader } from './PublicHeader'
import { onDay, timeOf, tomorrow, type Item } from './landing/sample'
import { useDemo } from './landing/useDemo'
import s from './Landing.module.css'

/** Фразы и то, что из них выходит. marks — места, которые понял разбор: проверены на сервере. */
const PHRASES: { text: string; marks: [number, number][]; out: string }[] = [
  { text: 'купить молоко вечером', marks: [[14, 21]], out: 'Сегодня вечером, в свободные полчаса' },
  { text: 'в пятницу с 10 до 12 воркшоп', marks: [[0, 9], [10, 20]], out: 'Пятница, 10:00–12:00' },
  { text: 'до среды сдать отчёт, важно', marks: [[0, 8], [22, 27]], out: 'Не позже среды, с пометкой «важно»' },
  { text: 'завтра в 9 зал, в 11 банк, вечером в кино', marks: [[0, 6], [7, 10], [16, 20], [27, 34]], out: 'Сразу три дела' },
  { text: 'разложи подготовку к защите на неделю', marks: [], out: 'ИИ разложит по дням вокруг занятых часов' },
]

export default function Landing() {
  const go = useGo()
  const demo = useDemo()
  const input = useRef<HTMLTextAreaElement>(null)

  /** В аккаунт — вместе с тем, что уже написано: после входа карман откроется с этими делами. */
  const start = (extra?: string) => {
    setPocketText([...demo.mine.map((m) => m.said), extra ?? ''].filter(Boolean).join('\n'))
    void go('/login?new', { state: { from: demo.mine.length || extra ? '/app?add' : '/app' } })
  }

  return (
    <div className={cx(s.page, 'sewn-right')}>
      <PublicHeader>
        <AppLink to="/login" className={s.enter}>
          Войти
        </AppLink>
      </PublicHeader>

      <main>
        <section className={s.hero}>
          <div className={s.pitch}>
            <h1>
              Просто напишите дело. <span>Оно само встанет в календарь.</span>
            </h1>
            <p>Карманный секретарь понимает день, время и длительность, находит свободное окно и записывает дело в ваш Google Календарь.</p>
          </div>
          <div className={s.begin}>
            <Button look="primary" className={s.cta} onClick={() => start(demo.showing ? '' : demo.text.trim())}>
              Начать бесплатно
            </Button>
            <p>Или попробуйте прямо здесь: поле внизу настоящее.</p>
          </div>
          <Day items={demo.items} day={demo.day} />
        </section>

        <section className={s.part}>
          <div>
            <h2>Пишите, как сказали бы вслух</h2>
            <p>Обычные фразы разбираются мгновенно и без ИИ, поэтому добавлять дела можно сколько угодно. Нажмите на любую и посмотрите вниз.</p>
          </div>
          <ul className={s.phrases}>
            {PHRASES.map((x) => (
              <li key={x.text}>
                <button
                  type="button"
                  onClick={() => {
                    demo.change(x.text)
                    input.current?.focus({ preventScroll: true })
                  }}
                >
                  <span className={s.said}>{sewn(x.text, x.marks)}</span>
                  <span className={s.got}>{x.out}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>

        <section className={s.part}>
          <div>
            <h2>Просьбы приходят предложениями</h2>
            <p>Близкие и коллеги предлагают вам дело, а вы соглашаетесь или нет. В календаре появляется только то, на что вы ответили «да».</p>
          </div>
          <SampleSlip />
        </section>

        <section className={s.part}>
          <div>
            <h2>Дела остаются вашими</h2>
          </div>
          <div className={s.prose}>
            <p>Всё записывается в ваш Google Календарь. Дела видны на телефоне, в почте и в любой программе, которой вы уже пользуетесь.</p>
            <p>Доступ можно отозвать в любой момент в настройках Google. Дела при этом никуда не денутся.</p>
          </div>
        </section>

        <section className={s.part}>
          <div>
            <h2>Из какой ткани сшить ваш?</h2>
            <p>Нажмите на образец — перекрасится весь сайт. Поменять ткань можно в любой момент.</p>
          </div>
          <div className={s.washes}>
            <Washes />
          </div>
        </section>

        <section className={s.last}>
          <h2>Что нужно сделать завтра?</h2>
          <Button look="primary" className={s.cta} onClick={() => start(demo.showing ? '' : demo.text.trim())}>
            Начать бесплатно
          </Button>
          <p>Обычные дела, календарь и совместные пространства — без ограничений. Через ИИ — три дела в день.</p>
        </section>
      </main>

      <footer className={s.footer}>
        <span>Карманный секретарь, 2026</span>
        <Link to="/privacy">Политика конфиденциальности</Link>
        <Link to="/personal-data">Согласие на обработку данных</Link>
      </footer>

      <DemoPocket demo={demo} input={input} onStart={start} />
    </div>
  )
}

function sewn(text: string, marks: [number, number][]) {
  const out = []
  let at = 0
  for (const [from, to] of marks) {
    out.push(text.slice(at, from), <mark key={from}>{text.slice(from, to)}</mark>)
    at = to
  }
  out.push(text.slice(at))
  return out
}

// ─── Образец дня ───────────────────────────────────────────────────────────

function Day({ items, day }: { items: Item[]; day: string }) {
  const list = useRef<HTMLOListElement>(null)
  const [done, setDone] = useState<Record<string, boolean>>({})
  const shown = onDay(items, day)
  useFlip(list, `${day}|${shown.map((i) => i.id).join()}`)
  // Первое, что видит посетитель: день раскладывается из кармана.
  useLayoutEffect(() => {
    if (list.current) deal([...list.current.children] as HTMLElement[], 80)
  }, [])
  return (
    <div className={s.day}>
      <h2>{day === tomorrow() ? 'Завтра' : longDate(fromKey(day))}</h2>
      <ol ref={list}>
        {shown.map((i) => (
          <li key={i.id} data-item={i.id} data-flip={i.id} data-flip-enter="none" data-mine={i.mine || undefined} data-done={done[i.id] || undefined} data-card style={{ '--tone': toneVar(i.tone) } as CSSProperties}>
            <time>{timeOf(i) || 'весь день'}</time>
            <span className={s.what}>
              <b>{i.title}</b>
              {i.start < 0 ? null : <span>{duration(i.minutes)}</span>}
            </span>
            <Check checked={Boolean(done[i.id])} label={`Сделано: ${i.title}`} onToggle={() => setDone((d) => ({ ...d, [i.id]: !d[i.id] }))} />
          </li>
        ))}
      </ol>
    </div>
  )
}

// ─── Карман ────────────────────────────────────────────────────────────────

type PocketProps = { demo: ReturnType<typeof useDemo>; input: React.RefObject<HTMLTextAreaElement>; onStart: (extra?: string) => void }

function DemoPocket({ demo, input, onStart }: PocketProps) {
  const [focused, setFocused] = useState(false)
  const added = demo.mine.length > 0 && !demo.text
  const many = demo.mine.reduce((n, m) => n + m.tasks, 0) > 1
  const up = demo.text ? demo.drafts.length > 0 || Boolean(demo.note) : added
  const kb = useKeyboardInset(focused)
  useRise(demo.paper, `${demo.drafts.length}-${Boolean(demo.note)}-${added}-${up}`)

  // Уезжающий листок не должен опустеть раньше, чем скроется.
  const shown = useRef<React.ReactNode>(null)
  if (up)
    shown.current = demo.note ? (
      <div className={p.foot}>
        <p className={p.note}>{demo.note.text}</p>
        {demo.note.ai ? (
          <Button look="primary" onClick={() => onStart(demo.text.trim())}>
            Войти и разложить
          </Button>
        ) : null}
      </div>
    ) : added ? (
      <div className={p.foot}>
        <p className={p.note}>{many ? 'Дела на местах. Сохранить их в вашем календаре?' : 'Дело на месте. Сохранить его в вашем календаре?'}</p>
        <Button look="primary" onClick={() => onStart()}>
          Создать аккаунт
        </Button>
      </div>
    ) : (
      <ul className={rows.list}>
        {demo.drafts.map((d, i) => (
          <DraftRow key={i} draft={d} foreign onEdit={(change) => demo.edit(i, change)} />
        ))}
      </ul>
    )

  return (
    <div className={p.pocket} data-open data-active={focused || demo.showing || undefined} style={{ '--kb': `${kb}px` } as CSSProperties}>
      <div ref={demo.paper} className={p.paper} data-paper data-up={up || undefined} data-spent={!up || undefined} aria-live="polite" onPointerDown={(e) => (e.target as HTMLElement).closest('input, select, button, a') || e.preventDefault()}>
        {shown.current}
      </div>
      <div className={p.dock} data-pocket>
        <form
          className={p.composer}
          onSubmit={(e) => {
            e.preventDefault()
            void demo.submit()
          }}
        >
          <Plus size={20} className={p.lead} aria-hidden />
          <PhraseInput
            ref={input}
            value={demo.text}
            preview={demo.preview}
            maxLength={300}
            placeholder={demo.mine.length ? 'Что ещё?' : 'Что нужно сделать?'}
            aria-label="Попробуйте: напишите дело обычными словами"
            onChange={demo.change}
            onSubmit={() => void demo.submit()}
            onFocus={() => {
              setFocused(true)
              demo.takeOver()
            }}
            onBlur={() => setFocused(false)}
          />
          {demo.text.trim() ? (
            <button type="submit" className={p.send} tabIndex={demo.showing ? -1 : 0}>
              <ArrowUp size={18} strokeWidth={2.6} aria-hidden />
              <span>Добавить</span>
            </button>
          ) : null}
        </form>
      </div>
    </div>
  )
}

// ─── Образец предложения ───────────────────────────────────────────────────

function SampleSlip() {
  const card = useRef<HTMLDivElement>(null)
  const [answer, setAnswer] = useState<'yes' | 'no' | null>(null)
  const reply = async (a: 'yes' | 'no') => {
    if (card.current) await leave(card.current, a === 'yes' ? 'pocket' : 'fade').finished.catch(() => undefined)
    setAnswer(a)
  }
  if (answer)
    return (
      <div className={s.answered}>
        <p>{answer === 'yes' ? '«Замер кухни» теперь в вашем календаре, а Сергей видит, что вы согласны.' : 'Сергей увидит отказ. В вашем календаре ничего не изменилось.'}</p>
        <Button look="quiet" onClick={() => setAnswer(null)}>
          Показать ещё раз
        </Button>
      </div>
    )
  return (
    <div ref={card} className={cx(slip.slip, s.slip)} data-paper>
      <p className={slip.from}>
        <Avatar name="Сергей" size={24} />
        Сергей, «Ремонт»
      </p>
      <h3>Замер кухни под столешницу</h3>
      <p className={slip.when}>завтра, 12:00–13:00</p>
      <div className={slip.actions}>
        <Button look="primary" onClick={() => void reply('yes')}>
          Принять
        </Button>
        <Button onClick={() => void reply('no')}>Отказаться</Button>
      </div>
    </div>
  )
}
