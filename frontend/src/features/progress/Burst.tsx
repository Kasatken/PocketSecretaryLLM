import type { CSSProperties } from 'react'
import { useStore } from '../../lib/store'
import { burst } from './celebrate'
import s from './Burst.module.css'

/** «+25» взлетает от отмеченного дела; новый уровень — нашивка по центру. */
export function Burst() {
  const b = useStore(burst)
  if (!b) return null
  const at = b.at ?? { x: window.innerWidth / 2, y: window.innerHeight * 0.6 }
  return (
    <div className={s.root} aria-live="polite" key={b.key}>
      <span className={s.xp} style={{ left: at.x, top: at.y } as CSSProperties}>
        +{b.xp}
      </span>
      {b.level ? (
        <div className={s.level}>
          <span>Новый уровень</span>
          <strong>{b.level}</strong>
        </div>
      ) : null}
    </div>
  )
}
