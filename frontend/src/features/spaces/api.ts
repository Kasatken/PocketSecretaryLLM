import { api } from '../../api/client'
import type { ApiEvent } from '../calendar/event'

export type Role = 'coordinator' | 'member' | 'observer'
export type Share = 'full' | 'partial' | 'view_only'
export type Face = { name: string; avatar: string }

export type Space = {
  id: number
  name: string
  space_type: string
  policy: string
  created_by: number
  created_at: string
  updated_at: string
  my_role: string
  my_share: string
  /** Сколько всего участников и кто, кроме вас. Приходит только в списке. */
  members?: number
  faces?: Face[]
}

export type SpaceMember = { user_id: number; display_name: string; email: string; avatar_url?: string; role: string; share_access: string }

export type Proposal = {
  id: number
  space_id: number
  author_id: number
  assignee_id: number
  title: string
  description: string
  proposed_start?: string
  proposed_end?: string
  status: string
  assignee_note: string
  google_event_id: string
  created_at: string
  updated_at: string
}

/** Предложение, на которое ждут моего ответа: сразу с тем, кто и откуда его прислал. */
export type PendingProposal = Proposal & { space_name: string; author_name: string; author_avatar: string }

export type Invite = { space_id: number; space_name: string; space_type: string; inviter: string; role: string; share_access: string; already_member: boolean }

export type Answer = { status: string; proposal?: Proposal; google_event_id?: string; event?: ApiEvent; calendar_warning?: string }

export const listSpaces = () => api<{ spaces: Space[] }>('/spaces').then((r) => r.spaces ?? [])
export const createSpace = (name: string, space_type: string) => api<{ space: Space }>('/spaces', { method: 'POST', body: { name, space_type } }).then((r) => r.space)
export const deleteSpace = (id: number) => api(`/spaces/${id}`, { method: 'DELETE' })
export const previewInvite = (token: string) => api<Invite>(`/space-invites/${encodeURIComponent(token)}`)
export const joinSpace = (token: string) => api<{ space: Space }>('/spaces/join', { method: 'POST', body: { token } }).then((r) => r.space)
export const createInvite = (id: number, body: { invited_email?: string; role: string; share_access: string; expires_days: number }) =>
  api<{ token: string; expires_at: string }>(`/spaces/${id}/invites`, { method: 'POST', body })
export const removeMember = (id: number, userId: number) => api(`/spaces/${id}/members/${userId}`, { method: 'DELETE' })
export const pendingProposals = () => api<{ total: number; proposals: PendingProposal[] }>('/spaces/pending-for-me').then((r) => r.proposals ?? [])

export async function loadSpace(id: number) {
  const [space, members, proposals] = await Promise.all([
    api<{ space: Space }>(`/spaces/${id}`),
    api<{ members: SpaceMember[] }>(`/spaces/${id}/members`),
    api<{ proposals: Proposal[] }>(`/spaces/${id}/proposals`),
  ])
  return { space: space.space, members: members.members ?? [], proposals: proposals.proposals ?? [] }
}

export const createProposal = (id: number, body: { assignee_id: number; title: string; description: string; proposed_start?: string; proposed_end?: string }) =>
  api<{ proposal: Proposal }>(`/spaces/${id}/proposals`, { method: 'POST', body }).then((r) => r.proposal)

export const respond = (id: number, proposalId: number, status: 'accepted' | 'declined', note = '') =>
  api<Answer>(`/spaces/${id}/proposals/${proposalId}/respond`, { method: 'POST', body: { status, assignee_note: note } })

export const inviteUrl = (token: string) => `${window.location.origin}${import.meta.env.BASE_URL}spaces?token=${encodeURIComponent(token)}`
