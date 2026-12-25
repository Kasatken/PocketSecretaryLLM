import { useEffect, useRef, useState } from 'react'
import { errorText } from '../../api/client'
import { useGo } from '../../app/nav'
import { extractInviteToken } from '../../lib/inviteLink'
import { Button, Skeleton, TextField } from '../../ui'
import { Dialog } from '../../ui/Dialog'
import { useOpenings } from '../../ui/useOpenings'
import { toast } from '../../ui/toast'
import { joinSpace, previewInvite, type Invite } from './api'
import { addSpace } from './store'
import { roleOf } from './words'
import s from './forms.module.css'

const TOKEN = /^[0-9a-z-]{16,}$/i

/** Вступление: сначала показываем, кто и куда зовёт, и только потом добавляем. Без ссылки — просим её вставить. */
export function JoinDialog({ token, onClose }: { token: string | null; onClose: () => void }) {
  const open = token !== null
  const last = useRef('')
  if (token !== null) last.current = token
  return (
    <Dialog open={open} onClose={onClose} label="Приглашение в пространство">
      <Join key={useOpenings(open)} token={last.current} onClose={onClose} />
    </Dialog>
  )
}

function Join({ token: given, onClose }: { token: string; onClose: () => void }) {
  const go = useGo()
  const [link, setLink] = useState('')
  const token = extractInviteToken(given || link)
  const complete = TOKEN.test(token)
  const [invite, setInvite] = useState<Invite | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setInvite(null)
    setError(null)
    if (!complete) return
    let current = true
    previewInvite(token).then(
      (i) => current && setInvite(i),
      (e) => current && setError(errorText(e, 'Приглашение не открылось.')),
    )
    return () => {
      current = false
    }
  }, [token, complete])

  const enter = async () => {
    if (!invite) return
    setBusy(true)
    try {
      if (!invite.already_member) {
        addSpace(await joinSpace(token))
        toast(`Вы в пространстве «${invite.space_name}»`)
      }
      onClose()
      void go(`/spaces/${invite.space_id}`)
    } catch (e) {
      setError(errorText(e, 'Вступить не получилось.'))
      setBusy(false)
    }
  }

  const waiting = complete && !invite && !error
  return (
    <div className={s.form}>
      <h2>{invite ? `«${invite.space_name}»` : 'Приглашение'}</h2>
      {given ? null : (
        <TextField
          label="Ссылка, которую вам прислали"
          value={link}
          placeholder="https://…"
          autoComplete="off"
          data-autofocus
          error={error}
          onChange={(e) => setLink(e.target.value)}
        />
      )}
      {waiting ? <Skeleton height="3rem" /> : null}
      {given && error ? <p className={s.lead}>{error}</p> : null}
      {invite ? (
        <p className={s.lead}>
          {invite.already_member ? 'Вы уже здесь.' : `${invite.inviter || 'Участник'} зовёт вас. ${roleOf(invite.role).label}: ${lowerFirst(roleOf(invite.role).can)}`}
        </p>
      ) : null}
      <div className={s.actions}>
        <Button onClick={onClose}>{given && error ? 'Закрыть' : 'Не сейчас'}</Button>
        {error && given ? null : (
          <Button look="primary" disabled={!invite} busy={busy} onClick={() => void enter()}>
            {invite?.already_member ? 'Открыть' : 'Вступить'}
          </Button>
        )}
      </div>
    </div>
  )
}

const lowerFirst = (t: string) => t.charAt(0).toLowerCase() + t.slice(1)
