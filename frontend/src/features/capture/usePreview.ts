import { useEffect, useState } from 'react'
import { parseText, type Parsed } from './capture'

export type Preview = { of: string; data: Parsed }

/** Разбирает текст, как только человек на миг остановился. Прошлый разбор остаётся на экране, пока едет новый. */
export function usePreview(text: string, parse: typeof parseText = parseText): Preview | null {
  const [preview, setPreview] = useState<Preview | null>(null)

  useEffect(() => {
    if (!text.trim()) {
      setPreview(null)
      return
    }
    const ctl = new AbortController()
    const timer = window.setTimeout(() => {
      parse(text, ctl.signal).then(
        (data) => setPreview({ of: text, data }),
        () => undefined, // подсказка необязательна: без неё ввод работает как обычно
      )
    }, 130)
    return () => {
      window.clearTimeout(timer)
      ctl.abort()
    }
  }, [text, parse])

  return preview
}
