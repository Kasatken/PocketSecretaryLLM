import { X } from 'lucide-react'
import type { CSSProperties, MouseEvent, ReactNode } from 'react'
import { atMinute, clock, fromKey } from '../../lib/dates'
import { cx } from '../../ui'
import { short } from '../calendar/actions'
import { toneVar } from '../calendar/event'
import { useClash } from '../calendar/useClash'
import type { Draft } from './capture'
import { dayLabel, durationLabel, minuteOf, timeLabel } from './draft'
import s from './DraftRow.module.css'

const DURATIONS = [15, 30, 45, 60, 90, 120, 180, 240]

type Props = {
  draft: Draft
  onEdit: (change: Partial<Draft>) => void
  onRemove?: () => void
  /** Дело не для моего календаря: сверять его с моими делами незачем. */
  foreign?: boolean
}

/** Разобранное дело: название и бирки, каждую можно поправить нажатием. */
export function DraftRow({ draft: d, onEdit, onRemove, foreign }: Props) {
  const minutes = d.duration || d.guess || 60
  const start = !foreign && d.date && d.time ? atMinute(fromKey(d.date), minuteOf(d.time)) : undefined
  const clash = useClash(start, start && new Date(start.getTime() + minutes * 60_000))
  return (
    <li className={s.row} data-draft data-card="full" style={{ '--tone': toneVar(d.color_id ? Number(d.color_id) : d.high ? 11 : 5) } as CSSProperties}>
      <div className={s.main}>
        <span className={s.title}>{d.title}</span>
        {clash ? (
          <span className={s.clash}>
            в это время «{short(clash.title, 28)}», {clock(clash.start)}
          </span>
        ) : null}
      </div>
      <div className={s.chips}>
        {d.high ? <span className={cx(s.chip, s.high)}>важно</span> : null}
        <Chip label="День" text={dayLabel(d)} known={Boolean((d.date && !d.day_guess) || d.until)}>
          <input
            type="date"
            aria-label={`День: ${dayLabel(d)}`}
            value={d.date ?? ''}
            onClick={openPicker}
            onChange={(e) => onEdit({ date: e.target.value || undefined, until: undefined, flexible: false, day_guess: undefined })}
          />
        </Chip>
        <Chip label="Время" text={timeLabel(d)} known={Boolean(d.time || d.part || d.deadline || d.after || d.all_day)}>
          <input
            type="time"
            aria-label={`Время: ${timeLabel(d)}`}
            step={300}
            value={d.time ?? ''}
            onClick={openPicker}
            onChange={(e) => onEdit({ time: e.target.value || undefined, part: undefined, deadline: undefined, after: undefined, all_day: false })}
          />
        </Chip>
        {d.all_day ? null : (
          <Chip label="Длительность" text={durationLabel(d)} known={Boolean(d.duration)}>
            <select aria-label="Длительность" value={minutes} onChange={(e) => onEdit({ duration: Number(e.target.value) })}>
              {[...new Set([...DURATIONS, minutes])]
                .sort((a, b) => a - b)
                .map((m) => (
                  <option key={m} value={m}>
                    {durationLabel({ title: '', duration: m })}
                  </option>
                ))}
            </select>
          </Chip>
        )}
        {onRemove ? <RemoveButton label={`Не добавлять «${d.title}»`} onClick={onRemove} /> : null}
      </div>
    </li>
  )
}

export function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button type="button" className={s.remove} aria-label={label} title={label} onClick={onClick}>
      <X size={15} aria-hidden />
    </button>
  )
}

/** Бирка: показывает понятое, а по нажатию открывает родной выбор даты или времени. */
function Chip({ label, text, known, children }: { label: string; text: string; known: boolean; children: ReactNode }) {
  return (
    <span className={cx(s.chip, s.edit, !known && s.guess)} title={`${label}: изменить`}>
      <span aria-hidden>{text}</span>
      {children}
    </span>
  )
}

function openPicker(e: MouseEvent<HTMLInputElement>) {
  try {
    e.currentTarget.showPicker()
  } catch {
    /* старый браузер откроет выбор сам */
  }
}
