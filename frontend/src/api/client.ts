/**
 * Единственная дверь в сеть. Здесь и только здесь: токен, его обновление, разбор ошибок.
 * Экраны не знают ни про 401, ни про заголовки — они получают данные или ApiError с готовой фразой.
 */

export class ApiError extends Error {
  status: number
  code: string
  body: Record<string, unknown>

  constructor(status: number, code: string, message: string, body: Record<string, unknown> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.body = body
  }
}

/** Текст любой ошибки для человека. */
export function errorText(e: unknown, fallback = 'Не получилось. Попробуйте ещё раз.'): string {
  return e instanceof ApiError && e.message ? e.message : fallback
}

export type RequestOptions = {
  method?: 'GET' | 'POST' | 'PATCH' | 'DELETE'
  body?: unknown
  query?: Record<string, string | number | undefined>
  signal?: AbortSignal
  /** Запрос должен уйти, даже если вкладку закрывают. */
  keepalive?: boolean
}

let accessToken: string | null = null
let refreshing: Promise<boolean> | null = null
let restoreSession: () => Promise<string | null> = async () => null

/** Сессия сообщает, как получить новый токен. */
export function configureAuth(restore: () => Promise<string | null>) {
  restoreSession = restore
}

export function setAccessToken(token: string | null) {
  accessToken = token
}

/** Сколько бы запросов ни упёрлось в 401 одновременно, обновление одно на всех. */
export function refreshAccess(): Promise<boolean> {
  refreshing ??= restoreSession()
    .then((token) => {
      accessToken = token
      return token !== null
    })
    .finally(() => {
      refreshing = null
    })
  return refreshing
}

export async function api<T = Record<string, unknown>>(path: string, options: RequestOptions = {}): Promise<T> {
  // Экран рисуется раньше, чем восстановлен вход: ждём токен, а не ловим заведомый отказ.
  if (!accessToken && refreshing) await refreshing.catch(() => undefined)
  const first = await send(path, options)
  if (first.status !== 401) return read<T>(first)
  if (await refreshAccess()) return read<T>(await send(path, options))
  throw new ApiError(401, 'unauthorized', 'Сессия закончилась. Войдите ещё раз.')
}

/** Запрос без токена: вход, регистрация, обновление сессии. */
export async function publicApi<T>(path: string, options: RequestOptions = {}): Promise<T> {
  return read<T>(await send(path, options, false))
}

async function send(path: string, o: RequestOptions, authorized = true): Promise<Response> {
  const query = new URLSearchParams()
  for (const [k, v] of Object.entries(o.query ?? {})) if (v !== undefined && v !== '') query.set(k, String(v))
  const url = `/api${path}${query.size ? `?${query}` : ''}`
  const headers: Record<string, string> = {}
  if (authorized && accessToken) headers.Authorization = `Bearer ${accessToken}`
  const form = o.body instanceof FormData
  if (o.body !== undefined && !form) headers['Content-Type'] = 'application/json'
  try {
    return await fetch(url, {
      method: o.method ?? 'GET',
      headers,
      credentials: 'include',
      signal: o.signal,
      keepalive: o.keepalive,
      body: form ? (o.body as FormData) : o.body === undefined ? undefined : JSON.stringify(o.body),
    })
  } catch (e) {
    if (o.signal?.aborted) throw e
    throw new ApiError(0, 'offline', 'Нет связи с сервером. Проверьте интернет.')
  }
}

async function read<T>(res: Response): Promise<T> {
  const text = await res.text()
  let body: Record<string, unknown> = {}
  try {
    body = text ? (JSON.parse(text) as Record<string, unknown>) : {}
  } catch {
    /* не JSON: старые ответы сервера бывают простым текстом */
  }
  if (res.ok) return body as T
  const code = typeof body.error === 'string' ? body.error : 'http_' + res.status
  const detail = typeof body.detail === 'string' ? body.detail : KNOWN_TEXT[text.trim()] ?? BY_STATUS[res.status] ?? ''
  throw new ApiError(res.status, code, detail || 'Сервер не ответил как надо. Попробуйте ещё раз.', body)
}

const BY_STATUS: Record<number, string> = {
  401: 'Войдите в аккаунт.',
  413: 'Файл или текст слишком большой.',
  429: 'Слишком много попыток. Подождите минуту.',
  502: 'Сервер перезапускается. Попробуйте через минуту.',
  503: 'Сервер временно недоступен.',
  504: 'Сервер не успел ответить. Попробуйте ещё раз.',
}

/** Простые текстовые ответы обработчиков входа. */
const KNOWN_TEXT: Record<string, string> = {
  'invalid credentials': 'Неверная почта или пароль.',
  'email already exists': 'Аккаунт с такой почтой уже есть. Войдите в него.',
  'invalid email': 'Проверьте адрес почты.',
  'password must contain at least 8 characters': 'Пароль должен быть не короче 8 символов.',
  'display name must be at least 2 characters': 'Имя должно быть не короче 2 символов.',
  'display name must be at most 80 characters': 'Имя должно быть не длиннее 80 символов.',
  'too many requests': 'Слишком много попыток. Подождите минуту.',
  'file too large': 'Фото слишком большое.',
  'unsupported image type (use JPEG, PNG, or WebP)': 'Подойдёт фото JPEG, PNG или WebP.',
}
