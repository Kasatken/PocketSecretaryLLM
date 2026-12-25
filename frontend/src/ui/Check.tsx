import type { MouseEvent } from 'react'
import s from './Check.module.css'

/** Пуговица: нажали — застегнули. Цвет берёт из --tone, поверхность под собой — из --under. */
export function Check({ checked, label, disabled, onToggle }: { checked: boolean; label: string; disabled?: boolean; onToggle: (at: { x: number; y: number }) => void }) {
  const press = (e: MouseEvent<HTMLButtonElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    onToggle({ x: r.left + r.width / 2, y: r.top })
  }
  return (
    <button type="button" className={s.check} role="checkbox" aria-checked={checked} aria-label={label} disabled={disabled} onClick={press}>
      <svg viewBox="0 0 24 24" aria-hidden>
        <path d="M6.5 12.5l3.6 3.6 7.4-8" pathLength={1} />
      </svg>
    </button>
  )
}
