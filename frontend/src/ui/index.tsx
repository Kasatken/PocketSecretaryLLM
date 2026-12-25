import { LoaderCircle } from 'lucide-react'
import { useId, useState, type ButtonHTMLAttributes, type CSSProperties, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import { Link, type LinkProps } from 'react-router-dom'
import { initialOf } from '../features/session/session'
import s from './ui.module.css'

export const cx = (...names: (string | false | null | undefined)[]) => names.filter(Boolean).join(' ')

type Look = 'primary' | 'soft' | 'quiet' | 'danger'

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & { look?: Look; busy?: boolean; wide?: boolean }

export function Button({ look = 'soft', busy = false, wide, className, children, disabled, type = 'button', ...rest }: ButtonProps) {
  return (
    <button type={type} className={cx(s.btn, s[look], wide && s.wide, className)} disabled={disabled || busy} aria-busy={busy || undefined} {...rest}>
      {busy ? <LoaderCircle size={16} className={s.spin} aria-hidden /> : null}
      {children}
    </button>
  )
}

export function ButtonLink({ look = 'soft', wide, className, ...rest }: LinkProps & { look?: Look; wide?: boolean }) {
  return <Link className={cx(s.btn, s[look], wide && s.wide, className)} {...rest} />
}

/** Кнопка из одного значка. label обязателен: без него её не услышит экранный диктор и не поймёт новичок. */
export function IconButton({ label, className, children, type = 'button', ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button type={type} className={cx(s.icon, className)} aria-label={label} title={label} {...rest}>
      {children}
    </button>
  )
}

export const Spinner = ({ size = 16 }: { size?: number }) => <LoaderCircle size={size} className={s.spin} aria-hidden />

type FieldProps = { label: string; hint?: ReactNode; error?: string | null }

export function TextField({ label, hint, error, className, ...rest }: FieldProps & InputHTMLAttributes<HTMLInputElement>) {
  const id = useId()
  return (
    <div className={cx(s.field, className)}>
      <label className={s.label} htmlFor={id}>
        {label}
      </label>
      <input id={id} className={s.input} aria-invalid={error ? true : undefined} aria-describedby={hint || error ? `${id}-hint` : undefined} {...rest} />
      <FieldNote id={`${id}-hint`} hint={hint} error={error} />
    </div>
  )
}

export function TextArea({ label, hint, error, className, ...rest }: FieldProps & TextareaHTMLAttributes<HTMLTextAreaElement>) {
  const id = useId()
  return (
    <div className={cx(s.field, className)}>
      <label className={s.label} htmlFor={id}>
        {label}
      </label>
      <textarea id={id} className={s.input} aria-invalid={error ? true : undefined} aria-describedby={hint || error ? `${id}-hint` : undefined} {...rest} />
      <FieldNote id={`${id}-hint`} hint={hint} error={error} />
    </div>
  )
}

export function SelectField({
  label,
  hint,
  value,
  onChange,
  options,
}: FieldProps & { value: string; onChange: (value: string) => void; options: readonly { value: string; label: string }[] }) {
  const id = useId()
  return (
    <div className={s.field}>
      <label className={s.label} htmlFor={id}>
        {label}
      </label>
      <select id={id} className={s.input} value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      <FieldNote id={`${id}-hint`} hint={hint} />
    </div>
  )
}

function FieldNote({ id, hint, error }: { id: string; hint?: ReactNode; error?: string | null }) {
  if (error)
    return (
      <p id={id} className={s.error} role="alert">
        {error}
      </p>
    )
  return hint ? (
    <p id={id} className={s.hint}>
      {hint}
    </p>
  ) : null
}

/** Выбор одного из нескольких: подложка переезжает к выбранному. */
export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: readonly { value: T; label: string }[]
  onChange: (value: T) => void
}) {
  const index = Math.max(0, options.findIndex((o) => o.value === value))
  return (
    <div
      className={s.segmented}
      role="radiogroup"
      aria-label={label}
      style={{ '--count': options.length, '--index': index } as CSSProperties}
      onKeyDown={(e) => {
        const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
        if (!step) return
        e.preventDefault()
        const next = (index + step + options.length) % options.length
        onChange(options[next].value)
        ;(e.currentTarget.children[next] as HTMLElement).focus()
      }}
    >
      {options.map((o, i) => (
        <button key={o.value} type="button" role="radio" aria-checked={i === index} tabIndex={i === index ? 0 : -1} className={s.segment} onClick={() => onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  )
}

/** У каждого свой цвет, и он не меняется от экрана к экрану. */
const toneOf = (name: string) => ([...name].reduce((n, c) => n + c.charCodeAt(0), 0) % 7) + 1

export function Avatar({ name, src, size = 32 }: { name: string; src?: string; size?: number }) {
  // Фото не открылось (нет сети, удалили файл) — показываем букву, а не сломанную картинку.
  const [broken, setBroken] = useState('')
  return (
    <span className={s.avatar} style={{ '--size': `${size / 16}rem`, '--hue': `var(--tone-${toneOf(name)})` } as CSSProperties} title={name}>
      {src && src !== broken ? <img src={src} alt="" width={size} height={size} loading="lazy" decoding="async" onError={() => setBroken(src)} /> : <span aria-hidden>{initialOf(name)}</span>}
    </span>
  )
}

/** Место под содержимое, которое ещё едет. Размер задаёт вызывающий — чтобы экран потом не прыгал. */
export const Skeleton = ({ width = '100%', height = '1rem' }: { width?: string; height?: string }) => (
  <span className={s.skeleton} style={{ display: 'block', width, height }} aria-hidden />
)

export function Empty({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className={s.empty}>
      <h2>{title}</h2>
      {children ? <p>{children}</p> : null}
      {action}
    </div>
  )
}

export { s as uiStyles }
