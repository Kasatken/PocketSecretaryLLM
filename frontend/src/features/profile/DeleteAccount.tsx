import { useState, type FormEvent } from 'react'
import { errorText } from '../../api/client'
import { Button, TextField } from '../../ui'
import { Dialog } from '../../ui/Dialog'
import { deleteAccount, type User } from '../session/session'
import s from '../spaces/forms.module.css'

/** Единственное действие в приложении, которое нельзя вернуть: поэтому окно, а не «Вернуть» в уведомлении. */
export function DeleteAccount({ user }: { user: User }) {
  const [open, setOpen] = useState(false)
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const asksPassword = user.has_password !== false

  const close = () => {
    if (busy) return
    setOpen(false)
    setPassword('')
    setError(null)
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (asksPassword && !password) return setError('Введите пароль.')
    setBusy(true)
    setError(null)
    try {
      await deleteAccount(password) // страница откроется заново
    } catch (err) {
      setError(errorText(err, 'Удалить не получилось.'))
      setBusy(false)
    }
  }

  return (
    <>
      <Button look="danger" onClick={() => setOpen(true)}>
        Удалить аккаунт
      </Button>
      <Dialog open={open} onClose={close} label="Удалить аккаунт?">
        <form className={s.form} onSubmit={submit}>
          <h2>Удалить аккаунт?</h2>
          <p className={s.lead}>Профиль, идеи, опыт и ваши предложения в пространствах исчезнут навсегда. Общие пространства перейдут другим участникам.</p>
          <p className={s.lead}>Дела в Google Календаре останутся, а доступ приложения к нему закроется.</p>
          {asksPassword ? (
            <TextField label="Пароль" type="password" value={password} autoComplete="current-password" data-autofocus error={error} onChange={(e) => setPassword(e.target.value)} />
          ) : error ? (
            <p className={s.alert} role="alert">
              {error}
            </p>
          ) : null}
          <div className={s.actions}>
            <Button onClick={close}>Оставить</Button>
            <Button look="danger" type="submit" busy={busy}>
              Удалить навсегда
            </Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}
