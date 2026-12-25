import { clock, relativeDay } from '../../lib/dates'
import type { Proposal, Role, Share, SpaceMember } from './api'

export const TYPES = [
  { value: 'work', label: 'Работа' },
  { value: 'personal', label: 'Личное' },
  { value: 'custom', label: 'Другое' },
] as const

export const typeLabel = (type: string) => TYPES.find((t) => t.value === type)?.label ?? 'Другое'

/** Роль сразу означает и доступ: отдельная настройка «частичный / полный» ни на что не влияла и только путала. */
export const ROLES: { value: Role; label: string; share: Share; can: string }[] = [
  { value: 'member', label: 'Участник', share: 'partial', can: 'Предлагает дела и отвечает на предложения.' },
  { value: 'observer', label: 'Наблюдатель', share: 'view_only', can: 'Видит договорённости и отвечает на предложения, но сам ничего не предлагает.' },
  { value: 'coordinator', label: 'Координатор', share: 'full', can: 'Предлагает дела, приглашает и убирает участников.' },
]

export const roleOf = (value: string) => ROLES.find((r) => r.value === value) ?? ROLES[0]

export const memberName = (m: Pick<SpaceMember, 'display_name' | 'email'> | undefined) => m?.display_name || m?.email || 'Бывший участник'

/** «завтра, 12:00–13:30» */
export function whenLabel(p: Pick<Proposal, 'proposed_start' | 'proposed_end'>): string {
  if (!p.proposed_start || !p.proposed_end) return 'без времени'
  const start = new Date(p.proposed_start)
  return `${relativeDay(start)}, ${clock(start)}–${clock(new Date(p.proposed_end))}`
}
