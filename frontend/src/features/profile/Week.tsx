import { type CSSProperties } from 'react'
import { api } from '../../api/client'
import { clock, dayMonthShort, plural, weekdayShort } from '../../lib/dates'
import { useLoad } from '../../lib/useLoad'
import { Button, Skeleton, cx } from '../../ui'
import s from './Week.module.css'

type Report = {
  week_label: string
  completed_this_week: number
  completed_last_week: number
  delta_pct: number | null
  streak: number
  best_day: { weekday: string; count: number }
  completions_by_day: { weekday: string; count: number }[]
  upcoming_events: { id: string; title: string; start: string }[] | null
  ai_narrative: string
  google_linked: boolean
}

/** Итоги недели. Собираются по кнопке: текст пишет ИИ, и делать это при каждом заходе в профиль незачем. */
export function Week() {
  const { data: r, error, loading, reload } = useLoad(() => api<Report>('/reports/weekly'), { lazy: true })

  return (
    <section aria-labelledby="week-h" className={s.week}>
      <h2 id="week-h">
        Итоги недели {r ? <span>{r.week_label}</span> : null}
      </h2>
      {r ? (
        <>
          <p>{summary(r)}</p>
          <Bars days={r.completions_by_day} best={r.best_day.count > 0 ? r.best_day.weekday : ''} />
          {r.ai_narrative ? <p className={s.story}>{r.ai_narrative}</p> : null}
          {r.upcoming_events?.length ? (
            <div>
              <h3>На следующей неделе</h3>
              <ul className={s.next}>
                {r.upcoming_events.map((e) => {
                  const at = new Date(e.start)
                  return (
                    <li key={e.id}>
                      <time dateTime={e.start}>
                        {weekdayShort(at)}, {dayMonthShort(at)}, {clock(at)}
                      </time>
                      {e.title}
                    </li>
                  )
                })}
              </ul>
            </div>
          ) : null}
        </>
      ) : loading ? (
        <div className={s.loading} aria-label="Отчёт собирается">
          <Skeleton width="60%" />
          <Skeleton height="6.5rem" />
          <Skeleton />
          <Skeleton width="80%" />
        </div>
      ) : (
        <>
          <p>{error ?? 'Посчитаю сделанное по дням, сравню с прошлой неделей и подскажу, что поменять в следующей.'}</p>
          <Button className={s.go} onClick={() => void reload()}>
            {error ? 'Повторить' : 'Подвести итоги'}
          </Button>
        </>
      )}
    </section>
  )
}

function summary(r: Report): string {
  const done = plural(r.completed_this_week, 'дело', 'дела', 'дел')
  if (!r.completed_this_week) return 'На этой неделе пока ничего не отмечено.'
  if (r.delta_pct === null) return `Сделано ${done}.`
  if (r.delta_pct === 0) return `Сделано ${done} — столько же, сколько на прошлой неделе.`
  return `Сделано ${done} — на ${Math.abs(r.delta_pct)}% ${r.delta_pct > 0 ? 'больше' : 'меньше'}, чем на прошлой неделе.`
}

function Bars({ days, best }: { days: Report['completions_by_day']; best: string }) {
  const max = Math.max(1, ...days.map((d) => d.count))
  return (
    <ul className={s.bars} aria-label="Сделано по дням">
      {days.map((d, i) => (
        <li key={d.weekday} className={cx(d.weekday === best && s.best)} style={{ '--h': d.count / max, '--i': i } as CSSProperties}>
          <span className={s.count}>{d.count || ''}</span>
          <span className={s.bar} />
          <span className={s.day}>{d.weekday}</span>
          <span className="visually-hidden">{plural(d.count, 'дело', 'дела', 'дел')}</span>
        </li>
      ))}
    </ul>
  )
}
