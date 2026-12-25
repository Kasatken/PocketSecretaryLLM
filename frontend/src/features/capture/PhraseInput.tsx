import { forwardRef, type ReactNode, type TextareaHTMLAttributes } from 'react'
import type { Preview } from './usePreview'
import s from './PhraseInput.module.css'

type Props = Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, 'value' | 'onChange' | 'onSubmit'> & {
  value: string
  preview: Preview | null
  onChange: (text: string) => void
  onSubmit: () => void
}

/**
 * Поле, где пишут обычными словами: под понятыми словами появляется строчка, высота растёт вместе с текстом.
 * Цвета задаёт окружение: --phrase, --phrase-hint, --stitch-color.
 */
export const PhraseInput = forwardRef<HTMLTextAreaElement, Props>(function PhraseInput({ value, preview, onChange, onSubmit, onKeyDown, ...rest }, ref) {
  return (
    <div className={s.write}>
      <div className={s.mirror} aria-hidden>
        {stitched(value, preview)}
      </div>
      <textarea
        ref={ref}
        className={s.input}
        value={value}
        rows={1}
        enterKeyHint="send"
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          onKeyDown?.(e)
          if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault()
            onSubmit()
          }
        }}
        {...rest}
      />
    </div>
  )
})

/** Копия текста под полем ввода: под понятыми словами — строчка. Заодно она задаёт высоту поля. */
function stitched(text: string, preview: Preview | null): ReactNode[] {
  const out: ReactNode[] = []
  let at = 0
  for (const span of preview?.data.spans ?? []) {
    // Разбор относится к чуть более раннему тексту: подчёркиваем только то, что с тех пор не изменилось.
    if (span.from < at || span.to > text.length || text.slice(span.from, span.to) !== preview!.of.slice(span.from, span.to)) continue
    out.push(text.slice(at, span.from), <mark key={span.from}>{text.slice(span.from, span.to)}</mark>)
    at = span.to
  }
  out.push(text.slice(at), '\u200b')
  return out
}
