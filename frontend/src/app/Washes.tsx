import type { CSSProperties } from 'react'
import { radioKeys } from '../ui/radioKeys'
import { WASHES, dye, useWash } from './theme'
import s from './Washes.module.css'

/** Образцы ткани. Новая краска растекается по экрану от того, который нажали. */
export function Washes() {
  const wash = useWash()
  return (
    <div className={s.washes} role="radiogroup" aria-label="Ткань" onKeyDown={radioKeys}>
      {WASHES.map((w) => (
        <button
          key={w.value}
          type="button"
          role="radio"
          aria-checked={w.value === wash}
          tabIndex={w.value === wash ? 0 : -1}
          className={s.wash}
          onClick={(e) => {
            const r = e.currentTarget.getBoundingClientRect()
            void dye(w.value, { x: r.left + r.width / 2, y: r.top + r.width / 2 })
          }}
        >
          <span style={{ '--swatch': w.bar } as CSSProperties} aria-hidden />
          {w.label}
        </button>
      ))}
    </div>
  )
}
