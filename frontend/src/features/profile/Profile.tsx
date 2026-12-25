import { Camera } from 'lucide-react'
import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { ApiError, api, errorText } from '../../api/client'
import { setTheme, useTheme, type ThemeChoice } from '../../app/theme'
import { deviceTimezone, plural, pluralWord } from '../../lib/dates'
import { CHRONOTYPE_OPTIONS } from '../../lib/chronotypes'
import { squarePhoto } from '../../lib/photo'
import { DEFAULT_TIMEZONE, TIMEZONE_OPTIONS, timezoneLabel } from '../../lib/timezones'
import { useLoad } from '../../lib/useLoad'
import { Avatar, Button, SelectField, Segmented, Skeleton, Spinner, TextArea, TextField, cx } from '../../ui'
import { toast, toastError } from '../../ui/toast'
import { levelShare, xpToNext } from '../progress/celebrate'
import { logout, nameOf, redeemPromo, updateProfile, uploadAvatar, useUser, type User } from '../session/session'
import { Week } from './Week'
import s from './Profile.module.css'

export default function Profile() {
  const user = useUser()
  const { hash } = useLocation()

  useEffect(() => {
    if (hash) document.getElementById(hash.slice(1))?.scrollIntoView({ block: 'center' })
  }, [hash])

  if (!user) return <Skeleton width="18rem" height="5.5rem" />
  return (
    <div className={s.page}>
      <div className={s.main}>
        <Identity user={user} />
        <Progress user={user} />
        <Week />
      </div>
      <aside className={s.side}>
        <GoogleLink />
        <Preferences user={user} />
        <Plan user={user} />
        <Appearance />
        <Exit />
      </aside>
    </div>
  )
}

// ─── Кто вы ────────────────────────────────────────────────────────────────

function Identity({ user }: { user: User }) {
  const [editing, setEditing] = useState(false)
  const [uploading, setUploading] = useState(false)

  const pickPhoto = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    setUploading(true)
    try {
      await uploadAvatar(await squarePhoto(file))
    } catch (err) {
      toastError(err instanceof ApiError ? err.message : 'Этот файл не открылся как фото. Подойдёт JPEG, PNG или WebP.')
    } finally {
      setUploading(false)
    }
  }

  return (
    <section className={s.identity}>
      <label className={s.photo} title="Сменить фото">
        <Avatar name={nameOf(user)} src={user.avatar_url} size={88} />
        <span className={s.camera} data-on={uploading || undefined}>
          {uploading ? <Spinner size={20} /> : <Camera size={20} aria-hidden />}
        </span>
        <input type="file" accept="image/*" aria-label="Сменить фото" onChange={(e) => void pickPhoto(e)} disabled={uploading} />
      </label>
      {editing ? (
        <IdentityForm user={user} onDone={() => setEditing(false)} />
      ) : (
        <div className={s.who}>
          <h1>{nameOf(user)}</h1>
          {user.display_name ? <p className={s.email}>{user.email}</p> : null}
          {user.bio ? <p className={s.bio}>{user.bio}</p> : null}
          <Button look="quiet" className={s.edit} onClick={() => setEditing(true)}>
            {user.bio ? 'Изменить' : 'Изменить имя или рассказать о себе'}
          </Button>
        </div>
      )}
    </section>
  )
}

function IdentityForm({ user, onDone }: { user: User; onDone: () => void }) {
  const [name, setName] = useState(user.display_name ?? '')
  const [bio, setBio] = useState(user.bio ?? '')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (name.trim().length < 2) return setError('Имя должно быть не короче 2 символов.')
    setBusy(true)
    try {
      await updateProfile({ display_name: name.trim(), bio: bio.trim() })
      onDone()
    } catch (err) {
      setError(errorText(err, 'Не сохранилось.'))
      setBusy(false)
    }
  }
  return (
    <form className={s.who} onSubmit={save}>
      <TextField label="Имя" value={name} maxLength={80} autoComplete="nickname" autoFocus error={error} onChange={(e) => setName(e.target.value)} />
      <TextArea label="О себе" value={bio} maxLength={2000} rows={3} hint="Помогает ИИ точнее раскладывать дела." onChange={(e) => setBio(e.target.value)} />
      <div className={s.row}>
        <Button look="primary" type="submit" busy={busy}>
          Сохранить
        </Button>
        <Button onClick={onDone}>Отмена</Button>
      </div>
    </form>
  )
}

// ─── Сколько сделано ───────────────────────────────────────────────────────

type Stats = { completed_week: number; total_completed: number; streak: number }

function Progress({ user }: { user: User }) {
  const { data: stats } = useLoad(() => api<Stats>('/auth/me/stats'))
  const { data: place } = useLoad(() => api<{ rank: number; total_users: number }>('/auth/me/xp-rank'))
  const xp = user.experience_points

  return (
    <section aria-labelledby="progress-h">
      <div className={s.level}>
        <h2 id="progress-h">Уровень {user.level}</h2>
        <p>
          ещё {xpToNext(xp)} XP до {user.level + 1}-го
        </p>
      </div>
      {/* Десять стежков — сто очков: каждое сделанное дело прошивает два с половиной */}
      <div className={s.seam} role="img" aria-label={`Пройдено ${Math.round(levelShare(xp) * 100)}% уровня`}>
        <span style={{ clipPath: `inset(0 ${100 - levelShare(xp) * 100}% 0 0)` }} />
      </div>
      <dl className={s.figures}>
        <Figure value={stats?.completed_week} label="за 7 дней" />
        <Figure value={stats?.streak} label={`${pluralWord(stats?.streak ?? 0, 'день', 'дня', 'дней')} подряд`} />
        <Figure value={stats?.total_completed} label="сделано всего" />
        {place?.total_users ? <Figure value={place.rank} label={`место из ${place.total_users.toLocaleString('ru-RU')}`} /> : null}
      </dl>
    </section>
  )
}

function Figure({ value, label }: { value: number | undefined; label: string }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd>{value === undefined ? <Skeleton width="2.5rem" height="1.75rem" /> : value.toLocaleString('ru-RU')}</dd>
    </div>
  )
}

// ─── Настройки ─────────────────────────────────────────────────────────────

type GoogleStatus = { configured: boolean; linked: boolean; google_email?: string }

function GoogleLink() {
  const { data, error, reload } = useLoad(() => api<GoogleStatus>('/auth/google/status'))
  return (
    <section id="calendar" aria-labelledby="google-h" className={s.block}>
      <h2 id="google-h">Google Календарь</h2>
      {error ? (
        <p>
          {error}{' '}
          <Button look="quiet" onClick={() => void reload()}>
            Повторить
          </Button>
        </p>
      ) : !data ? (
        <Skeleton height="1.5rem" width="70%" />
      ) : !data.configured ? (
        <p>Пока не настроен на сервере.</p>
      ) : data.linked ? (
        <p>
          Подключён{data.google_email ? <> — {data.google_email}</> : null}. <a href="/api/auth/google/start">Сменить аккаунт</a>
        </p>
      ) : (
        <>
          <p>Сюда записываются ваши дела. Без него добавлять их некуда.</p>
          <a className={s.connect} href="/api/auth/google/start">
            Подключить
          </a>
        </>
      )}
    </section>
  )
}

const NOTE_MAX = 280

function Preferences({ user }: { user: User }) {
  const saved = { note: user.personalization_note ?? '', chronotype: (user.chronotype ?? '').toLowerCase(), timezone: user.timezone || DEFAULT_TIMEZONE }
  const [note, setNote] = useState(saved.note)
  const [chronotype, setChronotype] = useState(saved.chronotype)
  const [timezone, setTimezone] = useState(saved.timezone)
  const [busy, setBusy] = useState(false)
  const dirty = note.trim() !== saved.note || chronotype !== saved.chronotype || timezone !== saved.timezone
  const device = deviceTimezone()
  const zones = TIMEZONE_OPTIONS.some((z) => z.value === timezone) ? TIMEZONE_OPTIONS : [{ value: timezone, label: timezone }, ...TIMEZONE_OPTIONS]

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await updateProfile({ personalization_note: note.trim(), chronotype, timezone })
      toast('Сохранено. Учту в следующий раз.')
    } catch (err) {
      toastError(errorText(err, 'Не сохранилось.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className={s.block} aria-labelledby="prefs-h" onSubmit={save}>
      <h2 id="prefs-h">Как вам удобнее</h2>
      <TextArea
        label="Что учитывать, когда я подбираю время"
        value={note}
        rows={3}
        maxLength={NOTE_MAX}
        placeholder="Например: созвоны не раньше 11, по пятницам без встреч после 16"
        hint={note.length > NOTE_MAX - 60 ? `Осталось ${plural(NOTE_MAX - note.length, 'символ', 'символа', 'символов')}` : undefined}
        onChange={(e) => setNote(e.target.value)}
      />
      <SelectField label="Когда вам легче думать" value={chronotype} onChange={setChronotype} options={CHRONOTYPE_OPTIONS} />
      <SelectField
        label="Часовой пояс"
        value={timezone}
        onChange={setTimezone}
        options={zones}
        hint={
          device && device !== timezone ? (
            <>
              На устройстве — {timezoneLabel(device)}.{' '}
              <button type="button" className={s.inline} onClick={() => setTimezone(device)}>
                Поставить его
              </button>
            </>
          ) : undefined
        }
      />
      <div className={cx(s.save, dirty && s.saveOn)} aria-hidden={!dirty}>
        <Button look="primary" type="submit" busy={busy} disabled={!dirty}>
          Сохранить
        </Button>
      </div>
    </form>
  )
}

function Plan({ user }: { user: User }) {
  const pro = user.plan === 'pro'
  const quota = user.smart_tasks_today
  const [code, setCode] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const apply = async (e: FormEvent) => {
    e.preventDefault()
    if (!code?.trim()) return setError('Введите промокод.')
    setBusy(true)
    setError(null)
    try {
      await redeemPromo(code)
      setCode(null)
      toast('Промокод сработал: у вас тариф Pro.')
    } catch (err) {
      setError(errorText(err, 'Промокод не сработал.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="plan-h" className={s.block}>
      <h2 id="plan-h">Тариф {pro ? 'Pro' : 'бесплатный'}</h2>
      <p>
        Обычные дела — без ограничений.
        {quota ? ` Через ИИ сегодня: ${quota.used} из ${quota.limit}${quota.used >= quota.limit ? `, снова — ${resetLabel(quota.resets_at)}` : ''}.` : ''}
      </p>
      {pro ? null : code === null ? (
        <Button look="quiet" className={s.edit} onClick={() => setCode('')}>
          У меня есть промокод
        </Button>
      ) : (
        <form className={s.promo} onSubmit={apply}>
          <TextField label="Промокод" value={code} autoComplete="off" spellCheck={false} maxLength={128} autoFocus error={error} onChange={(e) => setCode(e.target.value)} />
          <Button look="primary" type="submit" busy={busy}>
            Применить
          </Button>
        </form>
      )}
    </section>
  )
}

/** Лимит сбрасывается в полночь по UTC — показываем это местным временем. */
const resetLabel = (iso: string) => new Date(iso).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })

const THEMES: { value: ThemeChoice; label: string }[] = [
  { value: 'system', label: 'Системная' },
  { value: 'light', label: 'Светлая' },
  { value: 'dark', label: 'Тёмная' },
]

function Appearance() {
  const theme = useTheme()
  return (
    <section aria-labelledby="theme-h" className={s.block}>
      <h2 id="theme-h">Тема</h2>
      <Segmented label="Тема" value={theme} options={THEMES} onChange={setTheme} />
    </section>
  )
}

function Exit() {
  const [busy, setBusy] = useState(false)
  const pressed = useRef(false)
  const leave = async () => {
    if (pressed.current) return
    pressed.current = true
    setBusy(true)
    try {
      await logout()
    } catch (e) {
      pressed.current = false
      setBusy(false)
      toastError(errorText(e, 'Выйти не получилось. Проверьте связь.'))
    }
  }
  return (
    <div className={s.block}>
      <Button busy={busy} onClick={() => void leave()} className={s.exit}>
        Выйти из аккаунта
      </Button>
      <p className={s.legal}>
        <Link to="/privacy">Политика конфиденциальности</Link>
        <Link to="/personal-data">Согласие на обработку данных</Link>
      </p>
    </div>
  )
}
