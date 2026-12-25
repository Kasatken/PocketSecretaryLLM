import { Eye, EyeOff } from 'lucide-react'
import { useRef, useState, type CSSProperties, type FormEvent, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { Link, useLocation } from 'react-router-dom'
import { errorText } from '../api/client'
import pocket from '../features/capture/Pocket.module.css'
import { pocket as pocketStore } from '../features/capture/pocketStore'
import { login, register } from '../features/session/session'
import { springTiming } from '../motion/flip'
import { prefersReducedMotion } from '../motion/spring'
import { Button, TextField, cx } from '../ui'
import { PublicHeader } from './PublicHeader'
import s from './Auth.module.css'

/** Вход и регистрация: один листок из кармана, который переворачивается с одной стороны на другую. */
export default function Auth() {
  const location = useLocation()
  const [creating, setCreating] = useState(() => new URLSearchParams(location.search).has('new'))
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [visible, setVisible] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const sheet = useRef<HTMLDivElement>(null)
  const invited = String((location.state as { from?: string } | null)?.from ?? '').includes('token=')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      // Дальше ведёт Guest: он переходит внутрь, как только появился пользователь.
      await (creating ? register(email, password, name) : login(email, password))
    } catch (err) {
      setError(errorText(err, 'Войти не получилось.'))
      setBusy(false)
    }
  }

  /** Листок ныряет в карман и выезжает другой стороной. */
  const turnOver = () => {
    const flip = () => {
      flushSync(() => setCreating((v) => !v))
      setError(null)
    }
    const el = sheet.current
    if (!el || prefersReducedMotion()) return flip()
    const from = getComputedStyle(el).transform
    for (const a of el.getAnimations()) a.cancel()
    const down = 'translateY(calc(100% + 2rem))'
    const dive = el.animate([{ transform: from }, { transform: down }], { duration: 220, easing: 'cubic-bezier(0.4, 0, 1, 1)', fill: 'forwards' })
    dive.finished.then(
      () => {
        flip()
        el.animate([{ transform: down }, { transform: 'none' }], springTiming('spring'))
        dive.cancel()
      },
      () => undefined, // нажали ещё раз, пока листок уезжал: ведёт уже новое движение
    )
  }

  return (
    <div className={s.page}>
      <PublicHeader />
      <main className={s.scene}>
        <div ref={sheet} className={s.stack}>
          <Waiting tall={creating} />
          <form className={s.sheet} data-paper onSubmit={submit}>
            <h1>{creating ? 'Новый аккаунт' : 'Вход'}</h1>
            {invited ? <p className={s.lead}>Вас позвали в пространство. {creating ? 'Создайте аккаунт' : 'Войдите'} — и приглашение откроется.</p> : null}
            {creating ? <TextField label="Как к вам обращаться" value={name} required minLength={2} maxLength={80} autoComplete="nickname" onChange={(e) => setName(e.target.value)} /> : null}
            <TextField label="Почта" type="email" value={email} required autoComplete="email" inputMode="email" onChange={(e) => setEmail(e.target.value)} />
            <div className={s.password}>
              <TextField
                label="Пароль"
                type={visible ? 'text' : 'password'}
                value={password}
                required
                minLength={8}
                autoComplete={creating ? 'new-password' : 'current-password'}
                hint={creating ? 'Не короче 8 символов' : undefined}
                onChange={(e) => setPassword(e.target.value)}
              />
              <button type="button" aria-pressed={visible} aria-label="Показать пароль" title={visible ? 'Скрыть пароль' : 'Показать пароль'} onClick={() => setVisible((v) => !v)}>
                {visible ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
              </button>
            </div>
            {creating ? (
              <div className={s.consents}>
                <Consent>
                  Согласен с{' '}
                  <Link to="/privacy" target="_blank" rel="noreferrer">
                    политикой конфиденциальности
                  </Link>
                </Consent>
                <Consent>
                  Согласен на{' '}
                  <Link to="/personal-data" target="_blank" rel="noreferrer">
                    обработку персональных данных
                  </Link>
                </Consent>
              </div>
            ) : null}
            {error ? (
              <p className={s.error} role="alert">
                {error}
              </p>
            ) : null}
            <Button look="primary" type="submit" wide busy={busy} className={s.submit}>
              {creating ? 'Создать аккаунт' : 'Войти'}
            </Button>
          </form>
        </div>
      </main>
      <div className={pocket.pocket}>
        <div className={cx(pocket.dock, s.dock)}>
          <p>{creating ? 'Уже есть аккаунт?' : 'Впервые здесь?'}</p>
          <button type="button" onClick={turnOver}>
            {creating ? 'Войти' : 'Создать аккаунт'}
          </button>
        </div>
      </div>
    </div>
  )
}

const Consent = ({ children }: { children: ReactNode }) => (
  <label>
    <input type="checkbox" required />
    <span>{children}</span>
  </label>
)

const EXAMPLES = ['Созвон с Аней', 'Купить молоко', 'Вечером в кино']

/** Из-за листка выглядывают карточки. Если человек уже записал дела на главной — это они: видно, что ничего не потерялось. */
function Waiting({ tall }: { tall: boolean }) {
  const [mine] = useState(() => pocketStore.get().text.split('\n').map((t) => t.trim()).filter(Boolean).slice(0, 3))
  const list = mine.length ? mine : EXAMPLES
  return (
    <ul className={s.waiting} data-tall={tall || undefined} aria-hidden={mine.length ? undefined : true} aria-label="Ваши дела">
      {list.map((t, i) => (
        <li key={i} data-card style={{ '--tone': `var(--tone-${[5, 11, 1][i]})`, '--i': i } as CSSProperties}>
          <span>{t}</span>
        </li>
      ))}
    </ul>
  )
}
