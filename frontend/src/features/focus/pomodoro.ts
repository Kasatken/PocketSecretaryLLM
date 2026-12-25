import { createStore, useStore } from '../../lib/store'

/** Совпадает с <title> в index.html — для восстановления вкладки */
const TAB_TITLE = 'Карманный секретарь'

/** Переживает переключение вкладок навигации, разгрузку фоновой вкладки и перезагрузку страницы */
const STORAGE_KEY = 'pomodoro-timer-v1'

export type PomodoroPhase = 'work' | 'shortBreak' | 'longBreak'

export type PomodoroSettings = {
  workSec: number
  shortBreakSec: number
  longBreakSec: number
  /** Сколько рабочих блоков подряд до длинного перерыва */
  longBreakInterval: number
}

export const DEFAULT_POMODORO_SETTINGS: PomodoroSettings = {
  workSec: 25 * 60,
  shortBreakSec: 5 * 60,
  longBreakSec: 15 * 60,
  longBreakInterval: 4,
}

export const POMODORO_PRESETS: { id: string; label: string; settings: PomodoroSettings }[] = [
  { id: 'classic', label: 'Обычный: 25 минут работы, 5 отдыха', settings: DEFAULT_POMODORO_SETTINGS },
  {
    id: 'deep-focus',
    label: 'Глубокий: 50 минут работы, 10 отдыха',
    settings: { workSec: 50 * 60, shortBreakSec: 10 * 60, longBreakSec: 30 * 60, longBreakInterval: 2 },
  },
]

function clampInt(value: number, min: number, max: number, fallback: number): number {
  if (!Number.isFinite(value)) return fallback
  return Math.min(max, Math.max(min, Math.round(value)))
}

export function sanitizeSettings(raw: Partial<PomodoroSettings> | null | undefined): PomodoroSettings {
  const d = DEFAULT_POMODORO_SETTINGS
  return {
    workSec: clampInt(raw?.workSec ?? d.workSec, 60, 180 * 60, d.workSec),
    shortBreakSec: clampInt(raw?.shortBreakSec ?? d.shortBreakSec, 60, 60 * 60, d.shortBreakSec),
    longBreakSec: clampInt(raw?.longBreakSec ?? d.longBreakSec, 60, 120 * 60, d.longBreakSec),
    longBreakInterval: clampInt(raw?.longBreakInterval ?? d.longBreakInterval, 1, 12, d.longBreakInterval),
  }
}

export function phaseDurationSeconds(phase: PomodoroPhase, settings: PomodoroSettings): number {
  switch (phase) {
    case 'work':
      return settings.workSec
    case 'shortBreak':
      return settings.shortBreakSec
    case 'longBreak':
      return settings.longBreakSec
  }
}

export type State = {
  settings: PomodoroSettings
  phase: PomodoroPhase
  remaining: number
  running: boolean
  completedWork: number
  /** Пока идёт отсчёт — момент окончания текущей фазы (для устойчивости к throttling вкладки) */
  phaseEndsAtMs: number | null
  /** Фаза завершилась сама — ждём, когда пользователь подтвердит старт следующей */
  awaitingConfirmation: boolean
  /** Звук/уведомление о завершении уже показаны для текущего awaitingConfirmation */
  notified: boolean
}

export type Action =
  | { type: 'TICK' }
  | { type: 'TOGGLE' }
  | { type: 'RESET_SESSION' }
  | { type: 'START_WORK' }
  | { type: 'NOTIFIED' }
  | { type: 'UPDATE_SETTINGS'; settings: PomodoroSettings }

function transitionAfterWork(
  completedWork: number,
  settings: PomodoroSettings,
): { phase: PomodoroPhase; remaining: number } {
  if (completedWork % settings.longBreakInterval === 0) {
    return { phase: 'longBreak', remaining: settings.longBreakSec }
  }
  return { phase: 'shortBreak', remaining: settings.shortBreakSec }
}

/** Однократный переход на следующую фазу с остановкой — ждём явного подтверждения пользователя */
function completePhase(state: State): State {
  if (state.phase === 'work') {
    const completed = state.completedWork + 1
    const t = transitionAfterWork(completed, state.settings)
    return {
      ...state,
      phase: t.phase,
      remaining: t.remaining,
      completedWork: completed,
      running: false,
      phaseEndsAtMs: null,
      awaitingConfirmation: true,
      notified: false,
    }
  }
  return {
    ...state,
    phase: 'work',
    remaining: state.settings.workSec,
    running: false,
    phaseEndsAtMs: null,
    awaitingConfirmation: true,
    notified: false,
  }
}

export function reducer(state: State, action: Action): State {
  switch (action.type) {
    case 'TOGGLE': {
      if (state.running) {
        const rem =
          state.phaseEndsAtMs != null
            ? Math.max(0, Math.ceil((state.phaseEndsAtMs - Date.now()) / 1000))
            : state.remaining
        return { ...state, running: false, remaining: rem, phaseEndsAtMs: null }
      }
      return {
        ...state,
        running: true,
        phaseEndsAtMs: Date.now() + state.remaining * 1000,
        awaitingConfirmation: false,
        notified: false,
      }
    }
    case 'RESET_SESSION':
      // Полный сброс сессии — назад к первому рабочему блоку, а не только к началу текущей фазы
      return {
        ...state,
        phase: 'work',
        completedWork: 0,
        running: false,
        remaining: state.settings.workSec,
        phaseEndsAtMs: null,
        awaitingConfirmation: false,
        notified: false,
      }
    case 'START_WORK': {
      // «Фокус» на деле — это работа, даже если сейчас очередь перерыва. Начатый блок продолжаем, а не сбрасываем.
      if (state.running && state.phase === 'work') return state
      const remaining = state.phase === 'work' ? state.remaining : state.settings.workSec
      return { ...state, phase: 'work', remaining, running: true, phaseEndsAtMs: Date.now() + remaining * 1000, awaitingConfirmation: false, notified: false }
    }
    case 'NOTIFIED':
      return state.notified ? state : { ...state, notified: true }
    case 'UPDATE_SETTINGS': {
      const settings = sanitizeSettings(action.settings)
      if (state.running) {
        // Не прерываем активную сессию — новые длительности вступят в силу со следующей фазы
        return { ...state, settings }
      }
      const length = phaseDurationSeconds(state.phase, settings)
      // Меняли длину другой фазы — остаток текущей не трогаем.
      return { ...state, settings, remaining: length === phaseDurationSeconds(state.phase, state.settings) ? state.remaining : length }
    }
    case 'TICK': {
      if (!state.running || state.phaseEndsAtMs === null) return state
      const now = Date.now()
      if (now >= state.phaseEndsAtMs) {
        return completePhase(state)
      }
      const rem = Math.max(0, Math.ceil((state.phaseEndsAtMs - now) / 1000))
      return rem === state.remaining ? state : { ...state, remaining: rem }
    }
    default:
      return state
  }
}

export const initialState: State = {
  settings: DEFAULT_POMODORO_SETTINGS,
  phase: 'work',
  remaining: DEFAULT_POMODORO_SETTINGS.workSec,
  running: false,
  completedWork: 0,
  phaseEndsAtMs: null,
  awaitingConfirmation: false,
  notified: false,
}

function loadPersisted(): State {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return initialState
    const saved = JSON.parse(raw) as Partial<State>
    if (saved.phase !== 'work' && saved.phase !== 'shortBreak' && saved.phase !== 'longBreak') {
      return initialState
    }
    const phase = saved.phase
    const settings = sanitizeSettings(saved.settings)
    const base: State = {
      settings,
      phase,
      remaining: typeof saved.remaining === 'number' ? saved.remaining : phaseDurationSeconds(phase, settings),
      running: Boolean(saved.running),
      completedWork: typeof saved.completedWork === 'number' ? saved.completedWork : 0,
      phaseEndsAtMs: typeof saved.phaseEndsAtMs === 'number' ? saved.phaseEndsAtMs : null,
      awaitingConfirmation: Boolean(saved.awaitingConfirmation),
      notified: Boolean(saved.notified),
    }
    if (!base.running || base.phaseEndsAtMs === null) {
      return { ...base, running: false, phaseEndsAtMs: null }
    }
    const now = Date.now()
    if (now >= base.phaseEndsAtMs) {
      return completePhase(base)
    }
    return { ...base, remaining: Math.max(0, Math.ceil((base.phaseEndsAtMs - now) / 1000)) }
  } catch {
    return initialState
  }
}

/**
 * Один AudioContext на вкладку, создаётся/разблокируется по реальному клику (см. unlockChimeAudio).
 * Звук, запущенный таймером в фоне, слышен только если контекст уже был разблокирован жестом —
 * так требует autoplay policy браузеров (особенно строго в Safari).
 */
let chimeAudioCtx: AudioContext | null = null

/** Вызывать прямо из обработчика клика — иначе браузер молча заглушит звук таймера */
function unlockChimeAudio() {
  try {
    if (typeof window.AudioContext === 'undefined') return
    if (!chimeAudioCtx) chimeAudioCtx = new window.AudioContext()
    if (chimeAudioCtx.state === 'suspended') void chimeAudioCtx.resume()
  } catch {
    /* аудио недоступно */
  }
}

/** Мягкий двухнотный «колокольчик» через WebAudio — без внешнего аудиофайла */
function playChime() {
  const ctx = chimeAudioCtx
  if (!ctx) return
  try {
    if (ctx.state === 'suspended') void ctx.resume()
    const now = ctx.currentTime
    const filter = ctx.createBiquadFilter()
    filter.type = 'lowpass'
    filter.frequency.value = 1600
    filter.connect(ctx.destination)
    // Две ноты внахлёст (терция) с медленной атакой и долгим затуханием — звучит как тихий звоночек, а не сигнал тревоги
    ;[
      { offset: 0, freq: 659.25 },
      { offset: 0.22, freq: 523.25 },
    ].forEach(({ offset, freq }) => {
      const osc = ctx.createOscillator()
      const gain = ctx.createGain()
      osc.type = 'sine'
      osc.frequency.value = freq
      gain.gain.setValueAtTime(0.0001, now + offset)
      gain.gain.exponentialRampToValueAtTime(0.14, now + offset + 0.08)
      gain.gain.exponentialRampToValueAtTime(0.0001, now + offset + 0.9)
      osc.connect(gain)
      gain.connect(filter)
      osc.start(now + offset)
      osc.stop(now + offset + 0.9)
    })
  } catch {
    /* аудио недоступно (например, автоплей заблокирован) */
  }
}

function notifyPhaseComplete(nextPhase: PomodoroPhase) {
  if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return
  try {
    new Notification(TAB_TITLE, {
      body: nextPhase === 'work' ? 'Перерыв закончился — пора поработать' : 'Рабочий блок завершён — время на перерыв',
    })
  } catch {
    /* уведомления недоступны */
  }
}

// ─── Хранилище: таймер один на всё приложение ──────────────────────────────

export const pomodoro = createStore<State>(loadPersisted())
export const usePomodoro = () => useStore(pomodoro)

const dispatch = (action: Action) => pomodoro.set((s) => reducer(s, action))
const tick = () => dispatch({ type: 'TICK' })

let interval = 0

function react(state: State) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state))
  } catch {
    /* приватный режим */
  }
  if (state.running && !interval) interval = window.setInterval(tick, 1000)
  if (!state.running && interval) {
    window.clearInterval(interval)
    interval = 0
  }
  if (state.awaitingConfirmation && !state.notified) {
    playChime()
    notifyPhaseComplete(state.phase)
    dispatch({ type: 'NOTIFIED' })
  }
  document.title = state.awaitingConfirmation
    ? `${state.phase === 'work' ? 'Пора работать' : 'Пора отдохнуть'} — ${TAB_TITLE}`
    : state.running
      ? `${formatClock(state.remaining)} — ${TAB_TITLE}`
      : TAB_TITLE
}

pomodoro.subscribe(() => react(pomodoro.get()))
react(pomodoro.get())
// Фоновую вкладку браузер почти останавливает: вернулись — сразу догоняем настоящее время.
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'visible') tick()
})

// Таймер один на все вкладки: пауза или старт в соседней действуют и здесь.
window.addEventListener('storage', (e) => {
  if (e.key !== STORAGE_KEY) return
  const now = pomodoro.get()
  const other = loadPersisted()
  if (other.running !== now.running || other.phase !== now.phase || other.phaseEndsAtMs !== now.phaseEndsAtMs || other.completedWork !== now.completedWork)
    pomodoro.set({ ...other, notified: true }) // звонит та вкладка, где отсчёт закончился первым
})

/** Без жеста браузер не даст ни звука, ни уведомлений: вызывать из обработчика нажатия. */
function askForSound() {
  unlockChimeAudio()
  if (typeof Notification !== 'undefined' && Notification.permission === 'default') void Notification.requestPermission()
}

/** Старт или пауза. */
export function toggleTimer() {
  if (!pomodoro.get().running) askForSound()
  dispatch({ type: 'TOGGLE' })
}

export const resetTimer = () => dispatch({ type: 'RESET_SESSION' })
export const updateTimerSettings = (settings: PomodoroSettings) => dispatch({ type: 'UPDATE_SETTINGS', settings })

/** Доля пройденной фазы, 0…1. */
export const phaseProgress = (s: State) => 1 - s.remaining / Math.max(1, phaseDurationSeconds(s.phase, s.settings))

export function formatClock(totalSeconds: number): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${p(Math.floor(totalSeconds / 60))}:${p(totalSeconds % 60)}`
}

// ─── Над чем работаем ──────────────────────────────────────────────────────

const TASK_KEY = 'pomodoro-focus-task'
export const focusTask = createStore<string>(readTask())

function readTask(): string {
  try {
    return window.localStorage.getItem(TASK_KEY) ?? ''
  } catch {
    return ''
  }
}

focusTask.subscribe(() => {
  try {
    window.localStorage.setItem(TASK_KEY, focusTask.get())
  } catch {
    /* приватный режим */
  }
})

/** Начать работу над делом: одно нажатие вместо «придумай название, потом нажми старт». */
export function focusOn(title: string) {
  focusTask.set(title.slice(0, 120))
  askForSound()
  dispatch({ type: 'START_WORK' })
}
