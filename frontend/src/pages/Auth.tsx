import { Eye, EyeOff } from 'lucide-react'
import { useEffect, useRef, useState, type CSSProperties, type FormEvent, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { errorText } from '../api/client'
import pocket from '../features/capture/Pocket.module.css'
import { pocket as pocketStore } from '../features/capture/pocketStore'
import { goToGoogle, googleReturn, pathAfterLogin } from '../features/session/googleLogin'
import { login, register } from '../features/session/session'
import { springTiming } from '../motion/flip'
import { prefersReducedMotion } from '../motion/spring'
import { Button, TextField, cx } from '../ui'
import { PublicHeader } from './PublicHeader'
import s from './Auth.module.css'

/** Вход и регистрация: один листок из кармана, который переворачивается с одной стороны на другую. */
export default function Auth() {
  const location = useLocation()
  const navigate = useNavigate()
  const [creating, setCreating] = useState(() => new URLSearchParams(location.search).has('new'))
  /** Календарь Google нужен всем, поэтому регистрация начинается с него, а поля открываются по просьбе. */
  const [byMail, setByMail] = useState(false)
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [visible, setVisible] = useState(false)
  const [error, setError] = useState<string | null>(() => googleReturn(location.search)?.error ?? null)
  const [busy, setBusy] = useState(false)
  const sheet = useRef<HTMLDivElement>(null)
  const after = pathAfterLogin(location.search, location.state)
  const invited = Boolean(after?.includes('token='))

  // Ответ Google прочитан: убираем его из адреса, чтобы после обновления страницы не показать старую ошибку.
  const returned = googleReturn(location.search) !== null
  useEffect(() => {
    if (returned) navigate(creating ? '/login?new' : '/login', { replace: true, state: { from: after } })
  }, [returned, creating, after, navigate])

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

  /** Аккаунт через Google — тоже аккаунт: согласия нужны и здесь, а имя, почту и пароль заполнять незачем. */
  const withGoogle = (form: HTMLFormElement | null) => {
    const consents = [...(form?.querySelectorAll<HTMLInputElement>('input[type=checkbox]') ?? [])]
    if (!consents.every((c) => c.reportValidity())) return
    // В витрине без сервера окна Google нет.
    if (import.meta.env.MODE === 'demo') void login('', '')
    else goToGoogle(creating, after)
  }

  /** Листок ныряет в карман и выезжает другой стороной. */
  const turnOver = () => {
    const flip = () => {
      flushSync(() => {
        setCreating((v) => !v)
        setByMail(false)
      })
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

  const trouble = error ? (
    <p className={s.error} role="alert">
      {error}
    </p>
  ) : null
  const consents = creating ? (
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
  ) : null
  const google = (look: 'primary' | 'soft', note: string) => (
    <div className={s.google}>
      <Button look={look} wide className={s.submit} onClick={(e) => withGoogle(e.currentTarget.form)}>
        <GoogleMark />
        {creating ? 'Продолжить с Google' : 'Войти через Google'}
      </Button>
      <p>{note}</p>
    </div>
  )
  const short = creating && !byMail

  return (
    <div className={s.page}>
      <PublicHeader />
      <main className={s.scene}>
        <div ref={sheet} className={s.stack}>
          <Waiting tall={creating && byMail} />
          <form className={s.sheet} data-paper onSubmit={submit}>
            <h1>{creating ? 'Новый аккаунт' : 'Вход'}</h1>
            {invited ? <p className={s.lead}>Вас позвали в пространство. {creating ? 'Создайте аккаунт' : 'Войдите'} — и приглашение откроется.</p> : null}
            {short ? (
              <>
                {trouble}
                {consents}
                {google('primary', 'Календарь подключится сразу, пароль не нужен.')}
                <Button
                  look="quiet"
                  onClick={() => {
                    setByMail(true)
                    setError(null) // подсказка была про кнопку Google
                  }}
                >
                  Создать аккаунт по почте
                </Button>
              </>
            ) : (
              <>
                {creating ? <TextField label="Как к вам обращаться" value={name} required minLength={2} maxLength={80} autoComplete="nickname" autoFocus onChange={(e) => setName(e.target.value)} /> : null}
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
                {consents}
                {trouble}
                <Button look="primary" type="submit" wide busy={busy} className={s.submit}>
                  {creating ? 'Создать аккаунт' : 'Войти'}
                </Button>
                {creating ? null : google('soft', 'Забыли пароль? Если календарь подключён, войдите через Google.')}
              </>
            )}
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

const GoogleMark = () => (
  <svg viewBox="0 0 48 48" width="18" height="18" aria-hidden>
    <path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z" />
    <path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z" />
    <path fill="#FBBC05" d="M10.53 28.59A14.5 14.5 0 0 1 9.77 24c0-1.6.27-3.14.76-4.59l-7.98-6.19A23.99 23.99 0 0 0 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z" />
    <path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z" />
  </svg>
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
