import { deviceTimezone } from '../../lib/dates'
import { safeInternalPath } from '../../lib/safePath'

/** Куда вести после входа. Переживает уход на страницу Google: состояние роутера там теряется. */
const AFTER = 'after-login'

/** С чем человек вернулся от Google: сервер приводит на /login?google=in или ?google=error&reason=… */
export type GoogleReturn = { in: boolean; notice: string | null; error: string | null }

const TROUBLE: Record<string, string> = {
  access_denied: 'Вы закрыли окно Google. Попробуйте ещё раз или войдите по почте.',
  not_configured: 'Вход через Google пока не настроен на сервере. Войдите по почте.',
  no_account: 'Аккаунта с этим Google ещё нет. Отметьте согласия ниже и нажмите «Продолжить с Google».',
  email_taken: 'Аккаунт с этой почтой уже есть. Войдите с паролем или через тот Google, чей календарь в нём подключён.',
  no_email: 'Google не подтвердил вашу почту. Войдите по почте и паролю.',
  bad_state: 'Вход через Google занял слишком много времени. Попробуйте ещё раз.',
}

export function googleReturn(search: string): GoogleReturn | null {
  const q = new URLSearchParams(search)
  const result = q.get('google')
  const reason = q.get('reason') ?? ''
  if (result === 'in')
    return { in: true, error: null, notice: reason === 'password_reset' ? 'Вы подтвердили почту через Google. Прежний пароль больше не действует.' : null }
  if (result === 'error') return { in: false, notice: null, error: TROUBLE[reason] ?? 'Войти через Google не получилось. Попробуйте ещё раз.' }
  return null
}

/** Адрес, на который человек шёл до входа. */
export function pathAfterLogin(search: string, state: unknown): string | null {
  const asked = safeInternalPath((state as { from?: string } | null)?.from)
  return asked ?? (googleReturn(search) ? safeInternalPath(sessionStorage.getItem(AFTER)) : null)
}

/** Уводит на страницу Google. creating — согласия отмечены, новый аккаунт можно создать. */
export function goToGoogle(creating: boolean, after: string | null) {
  if (after) sessionStorage.setItem(AFTER, after)
  else sessionStorage.removeItem(AFTER)
  const q = new URLSearchParams({ tz: deviceTimezone() })
  if (creating) q.set('new', '1')
  window.location.assign(`/api/auth/google/login?${q}`)
}
