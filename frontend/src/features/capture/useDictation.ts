import { useCallback, useEffect, useRef, useState } from 'react'

/** Распознавание речи делает браузер. Звук к нам не попадает — приходит только готовый текст. */
type Alternative = { transcript: string }
type ResultEvent = { results: ArrayLike<ArrayLike<Alternative>> }
type Recognition = {
  lang: string
  interimResults: boolean
  continuous: boolean
  onresult: ((e: ResultEvent) => void) | null
  onerror: ((e: { error: string }) => void) | null
  onend: (() => void) | null
  start: () => void
  stop: () => void
  abort: () => void
}
type Engine = new () => Recognition

const engine = (): Engine | undefined => {
  const w = window as unknown as { SpeechRecognition?: Engine; webkitSpeechRecognition?: Engine }
  return w.SpeechRecognition ?? w.webkitSpeechRecognition
}

/** В Firefox распознавания нет — там кнопку не показываем вовсе. */
export const canDictate = () => Boolean(engine())

const TROUBLE: Record<string, string> = {
  'not-allowed': 'Браузер не дал доступ к микрофону. Разрешите его в настройках сайта — значок слева от адреса.',
  'service-not-allowed': 'Распознавание речи выключено. На iPhone включите «Диктовку» в настройках клавиатуры.',
  'audio-capture': 'Микрофон не найден. Проверьте, подключён ли он.',
  'no-speech': 'Ничего не услышал. Нажмите на микрофон и скажите ещё раз.',
  network: 'Браузер не смог распознать речь: нет связи с его сервисом. Напишите словами.',
  'language-not-supported': 'Этот браузер не распознаёт русскую речь.',
}

/**
 * Диктовка одной фразы. Текст приходит по мере речи, а замолчал — запись заканчивается сама.
 * onText получает весь сказанный текст с начала записи, onTrouble — что пошло не так, словами для человека.
 */
export function useDictation(onText: (said: string) => void, onTrouble: (text: string) => void) {
  const [listening, setListening] = useState(false)
  const current = useRef<Recognition | null>(null)
  const handlers = useRef({ onText, onTrouble })
  handlers.current = { onText, onTrouble }

  /** Бросить запись: текст уже отправили или правят руками, и запоздалый результат его не перепишет. */
  const cancel = useCallback(() => {
    const r = current.current
    if (!r) return
    current.current = null
    setListening(false)
    r.abort()
  }, [])

  const start = useCallback(() => {
    const Recognizer = engine()
    if (!Recognizer || current.current) return
    const r = new Recognizer()
    r.lang = 'ru-RU'
    r.interimResults = true
    r.continuous = false // на Android непрерывная запись повторяет слова; для ещё одной фразы нажимают снова
    const mine = () => current.current === r
    r.onresult = (e) => {
      if (!mine()) return
      const said = Array.from(e.results, (x) => x[0]?.transcript ?? '').join(' ')
      handlers.current.onText(said.replace(/\s+/g, ' ').trim())
    }
    r.onerror = (e) => {
      if (mine() && e.error !== 'aborted') handlers.current.onTrouble(TROUBLE[e.error] ?? 'Не получилось распознать речь. Попробуйте ещё раз.')
    }
    r.onend = () => {
      if (!mine()) return
      current.current = null
      setListening(false)
    }
    current.current = r
    setListening(true)
    try {
      r.start()
    } catch {
      current.current = null
      setListening(false)
      handlers.current.onTrouble('Микрофон занят. Попробуйте ещё раз.')
    }
  }, [])

  /** Договорил: браузер дораспознаёт хвост, и запись закончится сама. */
  const finish = useCallback(() => current.current?.stop(), [])

  useEffect(() => cancel, [cancel])
  return { listening, start, finish, cancel }
}
