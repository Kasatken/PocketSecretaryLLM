import { plural } from '../../lib/dates'
import { Avatar } from '../../ui'
import type { Face } from './api'
import s from './Faces.module.css'

/** Кто внутри: несколько лиц и общее число. */
export function Faces({ faces = [], total }: { faces?: Face[]; total?: number }) {
  if (!total) return null
  return (
    <span className={s.faces}>
      {faces.length ? (
        <span className={s.stack} aria-hidden>
          {faces.map((f, i) => (
            <Avatar key={i} name={f.name || 'Без имени'} src={f.avatar} size={28} />
          ))}
        </span>
      ) : null}
      {total === 1 ? 'Пока только вы' : plural(total, 'участник', 'участника', 'участников')}
    </span>
  )
}
