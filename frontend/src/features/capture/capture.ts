import { ApiError, api, publicApi } from '../../api/client'
import type { ApiEvent } from '../calendar/event'
import { tz } from '../calendar/store'
import { setQuota, type AiQuota } from '../session/session'

/** Дело, как его поняло приложение. Любое поле можно поправить и отправить обратно. */
export type Draft = {
  title: string
  date?: string
  until?: string
  flexible?: boolean
  /** День не назван: date — догадка. */
  day_guess?: boolean
  time?: string
  after?: string
  deadline?: string
  duration?: number
  guess?: number
  part?: 'morning' | 'lunch' | 'day' | 'afternoon' | 'evening' | 'late' | 'night'
  all_day?: boolean
  high?: boolean
  follows?: boolean
  color_id?: string
}

export type Span = { from: number; to: number; kind: 'date' | 'time' | 'part' | 'duration' | 'priority' }

/** Почему фразу лучше отдать ИИ. */
export type Reason = '' | 'empty' | 'no_title' | 'planning' | 'recurring' | 'relative' | 'unclear' | 'long' | 'question' | 'edit' | 'number'

/** ask — число, которое можно понять по-разному: где оно в тексте и какой это был бы день. */
export type Parsed = { ready: boolean; reason: Reason; tasks: Draft[]; spans: Span[]; ask?: { from: number; to: number; date: string } }

/** Дело, получившее место в календаре. */
export type PlacedTask = {
  title: string
  date: string
  time?: string
  end_time?: string
  kind: 'task' | 'break'
  picked?: boolean
  moved?: boolean
  clash?: string
  event?: ApiEvent
}

export type Outcome = {
  source: 'quick' | 'ai'
  tasks: PlacedTask[]
  events: ApiEvent[]
  failed?: number
  /** Не вошли в дневной лимит ИИ. */
  skipped?: string[]
  /** Занятость прочитать не удалось: дела могли лечь поверх других. */
  unchecked?: boolean
  smart_tasks_today?: AiQuota
}

export type Stage = '' | 'reading' | 'thinking' | 'saving'

export const parseText = (text: string, signal: AbortSignal) =>
  api<Parsed>('/calendar/parse', { method: 'POST', body: { text, tz: tz() }, signal })

/** Тот же разбор для гостя на главной: без входа и без сохранения. */
export const tryText = (text: string, signal: AbortSignal) => publicApi<Parsed>('/try', { method: 'POST', body: { text, tz: tz() }, signal })

/** attempt — метка отправки: повтор с той же меткой вернёт уже созданное, а не сделает дубли. */
export const createTasks = (tasks: Draft[], attempt: string) =>
  api<Outcome>('/calendar/events', { method: 'POST', body: { tasks, tz: tz(), request_id: attempt } })

/** Просит ИИ разложить текст. Сервер держит соединение и отвечает, как только меняется этап, — опрашивать его не нужно. */
export async function planWithAi(text: string, onStage: (stage: Stage) => void, signal: AbortSignal): Promise<Outcome> {
  try {
    const { job_id: job } = await api<{ job_id: string }>('/calendar/smart-task', { method: 'POST', body: { text, tz: tz(), mode: 'ai' }, signal })
    let stage: Stage = ''
    for (;;) {
      const r = await waitForNews(job, stage, signal)
      if (r.status === 'done') {
        const out = r as unknown as Outcome
        if (out.smart_tasks_today) setQuota(out.smart_tasks_today)
        return out
      }
      if (r.status === 'error') throw new ApiError(r.http_status ?? 500, r.error ?? 'ai_failed', r.detail ?? 'ИИ не справился. Попробуйте ещё раз.', r)
      stage = r.stage ?? ''
      onStage(stage)
    }
  } catch (e) {
    if (e instanceof ApiError && isQuota(e.body.smart_tasks_today)) setQuota(e.body.smart_tasks_today)
    throw e
  }
}

type JobNews = { status: string; stage?: Stage; error?: string; detail?: string; http_status?: number; [k: string]: unknown }

async function waitForNews(job: string, stage: Stage, signal: AbortSignal): Promise<JobNews> {
  for (let miss = 0; ; miss++) {
    const started = performance.now()
    try {
      const news = await api<JobNews>('/calendar/smart-task', { query: { job, wait: 20, stage }, signal })
      // Ответил сразу и без новостей — значит, ожидание не поддержано (другой процесс): не частим.
      if (news.status !== 'done' && news.status !== 'error' && news.stage === stage && performance.now() - started < 400) await pause(700, signal)
      return news
    } catch (e) {
      // Связь мигнула, а дело продолжает раскладываться на сервере: пробуем ещё, прежде чем сдаваться.
      const temporary = e instanceof ApiError && (e.status === 0 || e.status === 502 || e.status === 504)
      if (!temporary || miss >= 4) throw e
      await pause(1000 * (miss + 1), signal)
    }
  }
}

const isQuota = (q: unknown): q is AiQuota => typeof q === 'object' && q !== null && 'used' in q && 'limit' in q

function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const t = window.setTimeout(resolve, ms)
    signal.addEventListener('abort', () => {
      window.clearTimeout(t)
      reject(signal.reason)
    })
  })
}
