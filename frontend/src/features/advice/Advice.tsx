import { RotateCw } from 'lucide-react'
import { useEffect } from 'react'
import { api, errorText } from '../../api/client'
import { MINUTE } from '../../lib/dates'
import { createStore, useStore } from '../../lib/store'
import { IconButton, Skeleton, Spinner } from '../../ui'
import s from './Advice.module.css'

type State = { text: string | null; note: string | null; error: string | null; loading: boolean; at: number }

const advice = createStore<State>({ text: null, note: null, error: null, loading: false, at: 0 })

async function load(refresh: boolean) {
  const now = advice.get()
  if (now.loading || (!refresh && now.text && Date.now() - now.at < 30 * MINUTE)) return
  advice.set((s) => ({ ...s, loading: true, error: null }))
  try {
    const r = await api<{ advice: string | null; retry_suggest?: string }>('/calendar/daily-advice', { query: { refresh: refresh ? 1 : undefined } })
    advice.set({ text: r.advice?.trim() || null, note: r.retry_suggest ?? null, error: null, loading: false, at: Date.now() })
  } catch (e) {
    advice.set((s) => ({ ...s, loading: false, error: errorText(e, 'Совет не загрузился.') }))
  }
}

/** Совет дня от ИИ по расписанию на неделю. */
export function Advice() {
  const { text, note, error, loading } = useStore(advice)
  useEffect(() => {
    void load(false)
  }, [])

  return (
    <section className={s.advice} data-paper aria-labelledby="advice-h">
      <div className={s.head}>
        <h2 id="advice-h">Совет дня</h2>
        <IconButton label="Другой совет" onClick={() => void load(true)} disabled={loading}>
          {loading && text ? <Spinner size={17} /> : <RotateCw size={17} aria-hidden />}
        </IconButton>
      </div>
      {error ? <p className={s.error}>{error}</p> : null}
      {text ? (
        <p className={s.text} data-stale={loading || undefined}>
          {text}
        </p>
      ) : loading ? (
        <div className={s.wait} aria-label="Совет загружается">
          <Skeleton />
          <Skeleton />
          <Skeleton width="62%" />
        </div>
      ) : error ? null : (
        <p className={s.text}>Появится, когда в календаре будут дела.</p>
      )}
      {note ? <p className={s.note}>{note}</p> : null}
    </section>
  )
}
