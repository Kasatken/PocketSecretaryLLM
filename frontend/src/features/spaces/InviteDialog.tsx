import { useRef, useState } from 'react'
import { errorText } from '../../api/client'
import { dayMonth } from '../../lib/dates'
import { Button, TextField, uiStyles } from '../../ui'
import { Dialog } from '../../ui/Dialog'
import { radioKeys } from '../../ui/radioKeys'
import { useOpenings } from '../../ui/useOpenings'
import { createInvite, inviteUrl, type Role } from './api'
import { ROLES, roleOf } from './words'
import s from './forms.module.css'

const DAYS = 7
const canShare = typeof navigator !== 'undefined' && 'share' in navigator

/** Приглашение: выбрали роль — получили ссылку. Одна ссылка — один человек. */
export function InviteDialog({ open, onClose, spaceId, spaceName }: { open: boolean; onClose: () => void; spaceId: number; spaceName: string }) {
  return (
    <Dialog open={open} onClose={onClose} label="Пригласить">
      <Invite key={useOpenings(open)} spaceId={spaceId} spaceName={spaceName} onClose={onClose} />
    </Dialog>
  )
}

function Invite({ spaceId, spaceName, onClose }: { spaceId: number; spaceName: string; onClose: () => void }) {
  const [role, setRole] = useState<Role>('member')
  const [email, setEmail] = useState<string | null>(null)
  const [link, setLink] = useState<{ url: string; until: Date } | null>(null)
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const field = useRef<HTMLInputElement>(null)

  const copy = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
    } catch {
      field.current?.select() // во встроенных браузерах буфер закрыт: выделяем, чтобы скопировали руками
    }
  }
  const create = async () => {
    setBusy(true)
    setError(null)
    try {
      const r = await createInvite(spaceId, { role, share_access: roleOf(role).share, invited_email: email?.trim() || undefined, expires_days: DAYS })
      const url = inviteUrl(r.token)
      setLink({ url, until: new Date(r.expires_at) })
      void copy(url)
    } catch (e) {
      setError(errorText(e, 'Ссылка не создалась.'))
    } finally {
      setBusy(false)
    }
  }

  if (link)
    return (
      <div className={s.form}>
        <h2>Ссылка готова</h2>
        <p className={s.lead}>Отправьте её тому, кого зовёте. Сработает один раз, до {dayMonth(link.until)}.</p>
        <div className={s.link}>
          <input ref={field} className={uiStyles.input} readOnly value={link.url} aria-label="Ссылка-приглашение" onFocus={(e) => e.target.select()} />
          <Button look={canShare ? 'soft' : 'primary'} onClick={() => void copy(link.url)}>
            {copied ? 'Скопировано' : 'Скопировать'}
          </Button>
        </div>
        <div className={s.actions}>
          <Button look="quiet" onClick={() => setLink(null)}>
            Ещё одну
          </Button>
          {canShare ? (
            <Button look="primary" onClick={() => void navigator.share({ title: `Приглашение в «${spaceName}»`, url: link.url }).catch(() => undefined)}>
              Отправить
            </Button>
          ) : (
            <Button onClick={onClose}>Готово</Button>
          )}
        </div>
      </div>
    )

  return (
    <form
      className={s.form}
      onSubmit={(e) => {
        e.preventDefault()
        void create()
      }}
    >
      <h2>Пригласить в «{spaceName}»</h2>
      <div className={s.roles} role="radiogroup" aria-label="Кем будет" onKeyDown={radioKeys}>
        {ROLES.map((r) => (
          <button key={r.value} type="button" role="radio" aria-checked={r.value === role} tabIndex={r.value === role ? 0 : -1} className={s.role} onClick={() => setRole(r.value)}>
            <b>{r.label}</b>
            <span>{r.can}</span>
          </button>
        ))}
      </div>
      {email === null ? (
        <Button look="quiet" className={s.more} onClick={() => setEmail('')}>
          Только для определённой почты
        </Button>
      ) : (
        <TextField label="Почта, под которой человек войдёт" type="email" value={email} placeholder="name@example.com" autoComplete="off" autoFocus onChange={(e) => setEmail(e.target.value)} />
      )}
      {error ? (
        <p className={s.alert} role="alert">
          {error}
        </p>
      ) : null}
      <div className={s.actions}>
        <Button onClick={onClose}>Отмена</Button>
        <Button look="primary" type="submit" busy={busy}>
          Создать ссылку
        </Button>
      </div>
    </form>
  )
}
