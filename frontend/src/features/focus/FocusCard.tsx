import { Pause, Play, Settings2 } from 'lucide-react'
import { useId, useState, type CSSProperties, type FormEvent } from 'react'
import { useStore } from '../../lib/store'
import { Button, IconButton, TextField } from '../../ui'
import { Dialog } from '../../ui/Dialog'
import {
  POMODORO_PRESETS,
  focusTask,
  formatClock,
  phaseProgress,
  resetTimer,
  sanitizeSettings,
  toggleTimer,
  updateTimerSettings,
  usePomodoro,
  type PomodoroSettings,
} from './pomodoro'
import s from './Focus.module.css'

/** Таймер фокуса. suggestion — ближайшее дело: его можно взять в работу одним нажатием. */
export function FocusCard({ suggestion }: { suggestion?: string }) {
  const t = usePomodoro()
  const task = useStore(focusTask)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const maskId = useId()
  const work = t.phase === 'work'
  const idle = !t.running && !t.awaitingConfirmation && t.remaining === t.settings.workSec && t.completedWork === 0
  const interval = t.settings.longBreakInterval

  const status = t.awaitingConfirmation
    ? work
      ? 'Перерыв закончился'
      : 'Блок завершён, отдохните'
    : work
      ? `Блок ${(t.completedWork % interval) + 1} из ${interval}`
      : t.phase === 'longBreak'
        ? 'Большой перерыв'
        : 'Перерыв'

  return (
    <section className={s.card} aria-labelledby={`${maskId}-h`} data-running={(t.running && work) || undefined}>
      <div className={s.head}>
        <h2 id={`${maskId}-h`}>Фокус</h2>
        <IconButton label="Настроить таймер" onClick={() => setSettingsOpen(true)}>
          <Settings2 size={18} aria-hidden />
        </IconButton>
      </div>

      <div className={s.body}>
        {/* Круг прошивается стежок за стежком, пока идёт время */}
        <div className={s.dial}>
          <svg viewBox="0 0 120 120" aria-hidden style={{ '--p': phaseProgress(t) } as CSSProperties}>
            <mask id={maskId}>
              <circle className={s.dialMask} cx="60" cy="60" r="54" pathLength={1} />
            </mask>
            <circle className={s.dialBase} cx="60" cy="60" r="54" pathLength={60} />
            <circle className={s.dialFill} cx="60" cy="60" r="54" pathLength={60} mask={`url(#${maskId})`} data-rest={!work || undefined} />
          </svg>
          <span className={s.clock} role="timer" aria-live="off">
            {formatClock(t.remaining)}
          </span>
        </div>

        <div className={s.side}>
          <input
            className={s.task}
            value={task}
            maxLength={120}
            placeholder={suggestion ?? 'Над чем работаем?'}
            aria-label="Над чем работаем"
            onChange={(e) => focusTask.set(e.target.value)}
          />
          <p className={s.status}>{status}</p>
          <div className={s.actions}>
            <Button
              look={t.running ? 'soft' : 'primary'}
              onClick={() => {
                if (!task && suggestion && work && !t.running) focusTask.set(suggestion)
                toggleTimer()
              }}
            >
              {t.running ? <Pause size={16} aria-hidden /> : <Play size={16} aria-hidden />}
              {t.running ? 'Пауза' : t.awaitingConfirmation ? (work ? 'Работать' : 'Отдыхать') : idle ? 'Начать' : 'Продолжить'}
            </Button>
            {idle ? null : (
              <Button look="quiet" onClick={resetTimer}>
                Сбросить
              </Button>
            )}
          </div>
        </div>
      </div>

      <Dialog open={settingsOpen} onClose={() => setSettingsOpen(false)} label="Настройки таймера">
        <TimerSettings settings={t.settings} onDone={() => setSettingsOpen(false)} />
      </Dialog>
    </section>
  )
}

const same = (a: PomodoroSettings, b: PomodoroSettings) =>
  a.workSec === b.workSec && a.shortBreakSec === b.shortBreakSec && a.longBreakSec === b.longBreakSec && a.longBreakInterval === b.longBreakInterval

function TimerSettings({ settings, onDone }: { settings: PomodoroSettings; onDone: () => void }) {
  const [form, setForm] = useState({
    work: String(settings.workSec / 60),
    short: String(settings.shortBreakSec / 60),
    long: String(settings.longBreakSec / 60),
    every: String(settings.longBreakInterval),
  })
  const field = (key: keyof typeof form) => ({
    value: form[key],
    inputMode: 'numeric' as const,
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => setForm((f) => ({ ...f, [key]: e.target.value.replace(/\D/g, '').slice(0, 3) })),
  })
  const save = (e: FormEvent) => {
    e.preventDefault()
    updateTimerSettings(
      sanitizeSettings({
        workSec: Number(form.work) * 60,
        shortBreakSec: Number(form.short) * 60,
        longBreakSec: Number(form.long) * 60,
        longBreakInterval: Number(form.every),
      }),
    )
    onDone()
  }
  return (
    <form className={s.settings} onSubmit={save}>
      <h2>Настройки таймера</h2>
      <div className={s.presets}>
        {POMODORO_PRESETS.map((p) => (
          <button
            key={p.id}
            type="button"
            className={s.preset}
            aria-pressed={same(p.settings, settings)}
            onClick={() => {
              updateTimerSettings(p.settings)
              onDone()
            }}
          >
            {p.label}
          </button>
        ))}
      </div>
      <div className={s.grid}>
        <TextField label="Работа, минут" {...field('work')} />
        <TextField label="Перерыв, минут" {...field('short')} />
        <TextField label="Большой перерыв, минут" {...field('long')} />
        <TextField label="Большой после блоков" {...field('every')} />
      </div>
      <Button look="primary" type="submit" wide>
        Сохранить
      </Button>
    </form>
  )
}
