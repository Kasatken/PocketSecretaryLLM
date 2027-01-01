import { api, configureAuth, publicApi, refreshAccess, setAccessToken, ApiError } from '../../api/client'
import { deviceTimezone } from '../../lib/dates'
import { createStore, useStore } from '../../lib/store'
import { googleReturn } from './googleLogin'

export type AiQuota = { used: number; limit: number; resets_at: string }

export type User = {
  id: number
  email: string
  display_name: string
  avatar_url?: string
  bio?: string
  personalization_note?: string
  chronotype?: string
  timezone?: string
  experience_points: number
  level: number
  plan: string
  /** false — входит через Google, пароля нет. */
  has_password?: boolean
  created_at?: string
  updated_at?: string
  last_login_at?: string | null
  smart_tasks_today?: AiQuota
}

export type ProfilePatch = Partial<Pick<User, 'display_name' | 'bio' | 'personalization_note' | 'chronotype' | 'timezone'>>

/** offline — вход, скорее всего, есть, но сервер сейчас не отвечает: это не повод выгонять человека. */
type Session = { status: 'loading' | 'guest' | 'user' | 'offline'; user: User | null }
type Payload = { access_token: string; user: User }

const session = createStore<Session>({ status: 'loading', user: null })

export const useSession = () => useStore(session)
/** Пользователь на экранах, куда гостей не пускают. */
export const useUser = () => useStore(session, (s) => s.user)
export const currentUser = () => session.get().user

/** Чьи данные сейчас лежат в памяти вкладки. */
let owner = 0
const SIGNED_IN = 'signed-in'
/** Кто входил в этом браузере последним. */
const LAST_USER = 'last-user'
/** Личное, что живёт в браузере, а не на сервере. Другому человеку оно достаться не должно. */
const PERSONAL = ['pocketsecret-smart-task-presets-v1', 'pomodoro-focus-task']

const isStranger = (id: number) => {
  const known = owner || Number(localStorage.getItem(LAST_USER) ?? 0)
  return known !== 0 && known !== id
}

/** Похоже, что человек уже входил: можно рисовать приложение, не дожидаясь ответа сервера. */
export const wasSignedIn = () => localStorage.getItem(SIGNED_IN) === '1'
/** Точно гость: сервер уже отвечал, что входа нет. */
const isKnownGuest = () => localStorage.getItem(SIGNED_IN) === '0'

function enter(p: Payload) {
  if (isStranger(p.user.id)) {
    // Вошёл другой человек. Вкладка помнит чужие дела — начинаем с чистого листа, а не чистим хранилища по одному.
    localStorage.setItem(SIGNED_IN, '1')
    localStorage.setItem(LAST_USER, String(p.user.id))
    for (const key of PERSONAL) localStorage.removeItem(key)
    window.location.reload()
    return
  }
  owner = p.user.id
  localStorage.setItem(LAST_USER, String(owner))
  localStorage.setItem(SIGNED_IN, '1')
  setAccessToken(p.access_token)
  session.set({ status: 'user', user: p.user })
}

function leave() {
  setAccessToken(null)
  session.set({ status: 'guest', user: null })
}

configureAuth(async () => {
  try {
    const p = await publicApi<Payload>('/auth/refresh', { method: 'POST' })
    const stranger = isStranger(p.user.id)
    enter(p)
    // Рядом вошёл другой человек: запрос прежнего не должен уйти с его токеном. Страница уже перезагружается.
    if (stranger) return new Promise<never>(() => undefined)
    return p.access_token
  } catch (e) {
    // Выход — это только отказ в доступе. Пропала сеть или сервер перезапускается — человек остаётся на месте.
    if (!(e instanceof ApiError) || (e.status !== 401 && e.status !== 403)) throw e
    localStorage.setItem(SIGNED_IN, '0')
    leave()
    return null
  }
})

/** Восстанавливает вход по cookie. Вызывается один раз при запуске; гостя, который уже был здесь, не переспрашиваем — если только он не вернулся от Google. */
export async function restore() {
  if (isKnownGuest() && !googleReturn(window.location.search)?.in) return leave()
  if (session.get().status !== 'user') session.set({ status: 'loading', user: null })
  await refreshAccess().catch(() => {
    if (wasSignedIn()) session.set({ status: 'offline', user: null })
    else leave()
  })
}

// «Выйти» → «Назад»: браузер достаёт страницу из памяти вместе с чужими делами.
window.addEventListener('pageshow', (e) => {
  if (e.persisted && !wasSignedIn()) window.location.reload()
})

export async function login(email: string, password: string) {
  enter(await publicApi<Payload>('/auth/login', { method: 'POST', body: { email, password } }))
}

export async function register(email: string, password: string, displayName: string) {
  enter(
    await publicApi<Payload>('/auth/register', {
      method: 'POST',
      body: { email, password, display_name: displayName.trim(), timezone: deviceTimezone() },
    }),
  )
}

/** Выход. Страница открывается заново: в памяти не остаётся ничего. Нет связи — ошибка: cookie может снять только сервер. */
export async function logout() {
  await publicApi('/auth/logout', { method: 'POST' })
  localStorage.removeItem('pomodoro-focus-task')
  startOver()
}

/** Удаляет аккаунт навсегда вместе со всем личным, что осталось в этом браузере. */
export async function deleteAccount(password: string) {
  await api('/auth/me', { method: 'DELETE', body: { password } })
  for (const key of [...PERSONAL, LAST_USER]) localStorage.removeItem(key)
  startOver()
}

function startOver() {
  localStorage.setItem(SIGNED_IN, '0')
  sessionStorage.removeItem('pocket-text')
  window.location.assign(import.meta.env.BASE_URL)
}

/** Сервер прислал свежего пользователя (опыт, профиль). Квоту сохраняем: она приходит не в каждом ответе. */
export function setUser(user: User) {
  session.set((s) => ({ status: 'user', user: { ...user, smart_tasks_today: user.smart_tasks_today ?? s.user?.smart_tasks_today } }))
}

export function setQuota(quota: AiQuota) {
  session.set((s) => (s.user ? { ...s, user: { ...s.user, smart_tasks_today: quota } } : s))
}

export async function updateProfile(patch: ProfilePatch) {
  setUser((await api<{ user: User }>('/auth/me', { method: 'PATCH', body: patch })).user)
}

export async function uploadAvatar(photo: Blob) {
  const form = new FormData()
  form.append('avatar', photo, 'avatar.jpg')
  setUser((await api<{ user: User }>('/auth/me/avatar', { method: 'POST', body: form })).user)
}

export async function redeemPromo(code: string): Promise<{ alreadyPro: boolean }> {
  const r = await api<{ user?: User; already_pro?: boolean }>('/auth/me/promo', { method: 'POST', body: { code: code.trim() } })
  if (r.user) setUser(r.user)
  return { alreadyPro: Boolean(r.already_pro) }
}

export const nameOf = (u: User | null) => u?.display_name?.trim() || u?.email || ''
export const initialOf = (name: string) => name.trim().charAt(0).toUpperCase() || '?'
