import { ChevronDown, ChevronLeft, Send, UserPlus, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { errorText } from '../../api/client'
import { AppLink, useGo } from '../../app/nav'
import { useNow } from '../../lib/useNow'
import { useFlip } from '../../motion/flip'
import { sharedName } from '../../motion/viewTransition'
import { Avatar, Button, Empty, IconButton, Skeleton, cx } from '../../ui'
import { confirm } from '../../ui/confirm'
import { toast, toastError } from '../../ui/toast'
import { openPocket } from '../capture/pocketStore'
import { useUser } from '../session/session'
import { deleteSpace, removeMember, type Face, type PendingProposal, type Proposal, type SpaceMember } from './api'
import { InviteDialog } from './InviteDialog'
import { ProposeDialog } from './ProposeDialog'
import { Slip } from './Slip'
import { forgetMember, forgetSpace, usePending, useSpace } from './store'
import { useAnswer } from './useAnswer'
import { memberName, roleOf, typeLabel, whenLabel } from './words'
import s from './Space.module.css'

export default function SpaceScreen() {
  const id = Number(useParams().id)
  const { known: space, detail, error } = useSpace(id)
  const pending = usePending()
  const me = useUser()?.id
  const go = useGo()
  const [params, setParams] = useSearchParams()
  const [dialog, setDialog] = useState<'invite' | 'propose' | null>(null)

  // Только что создали: сразу предлагаем позвать людей.
  useEffect(() => {
    if (!params.has('invite')) return
    setDialog('invite')
    setParams({}, { replace: true })
  }, [params, setParams])

  if (!space)
    return error ? (
      <Empty title="Пространство не открылось" action={<Button onClick={() => void go('/spaces')}>Ко всем пространствам</Button>}>
        {error}
      </Empty>
    ) : (
      <Skeleton width="16rem" height="2.5rem" />
    )

  const others = detail?.members.filter((m) => m.user_id !== me) ?? []
  const coordinator = space.my_role === 'coordinator'
  const mayPropose = space.my_role !== 'observer' && space.my_share !== 'view_only'

  return (
    <>
      <AppLink to="/spaces" end className={s.back}>
        <ChevronLeft size={17} aria-hidden />
        Вместе
      </AppLink>
      <header className={s.head}>
        <div>
          <h1 className="vt-title" style={{ viewTransitionName: sharedName('space', String(space.id)) }}>{space.name}</h1>
          <p>
            {typeLabel(space.space_type)}, вы {roleOf(space.my_role).label.toLowerCase()}
          </p>
        </div>
        <div className={s.buttons}>
          {coordinator ? (
            <Button onClick={() => setDialog('invite')}>
              <UserPlus size={17} aria-hidden />
              Пригласить
            </Button>
          ) : null}
          {mayPropose && others.length ? (
            <Button look="primary" onClick={() => setDialog('propose')}>
              <Send size={16} aria-hidden />
              Предложить дело
            </Button>
          ) : null}
        </div>
      </header>

      {error && !detail ? (
        <p className={s.meta}>{error}</p>
      ) : (
        <div className={s.page}>
          <Proposals
            // Пока пространство загружается, показываем то, что уже известно из списка: листки переезжают, а не мигают.
            proposals={detail?.proposals ?? pending.filter((p) => p.space_id === id)}
            loading={!detail}
            members={detail?.members}
            me={me}
            empty={
              others.length ? (
                <Empty title="Предложений пока нет" action={mayPropose ? <Button onClick={() => setDialog('propose')}>Предложить дело</Button> : undefined}>
                  Напишите, что и когда нужно сделать. Согласится — дело само встанет в календарь того, кто его взял.
                </Empty>
              ) : (
                <Empty title="Пока здесь только вы" action={coordinator ? <Button onClick={() => setDialog('invite')}>Пригласить</Button> : undefined}>
                  Отправьте ссылку близким или коллегам — и можно будет предлагать друг другу дела.
                </Empty>
              )
            }
          />
          {detail ? (
            <Members members={detail.members} me={me} spaceId={space.id} spaceName={space.name} creator={space.created_by} coordinator={coordinator} />
          ) : (
            <Skeleton height="9rem" />
          )}
        </div>
      )}

      <InviteDialog open={dialog === 'invite'} onClose={() => setDialog(null)} spaceId={space.id} spaceName={space.name} />
      <ProposeDialog open={dialog === 'propose'} onClose={() => setDialog(null)} spaceId={space.id} people={others} />
    </>
  )
}

// ─── Предложения ───────────────────────────────────────────────────────────

const startOf = (p: Proposal) => (p.proposed_start ? new Date(p.proposed_start).getTime() : Infinity)

/** Раскладываем по тому, чей сейчас ход: мой, чужой, договорились, уже прошло. */
function sort(proposals: Proposal[], me: number | undefined, now: Date) {
  const mine: Proposal[] = []
  const waiting: Proposal[] = []
  const agreed: Proposal[] = []
  const past: Proposal[] = []
  for (const p of proposals) {
    if (p.status === 'pending') (p.assignee_id === me ? mine : waiting).push(p)
    else if (p.status === 'accepted' && (!p.proposed_end || new Date(p.proposed_end) > now)) agreed.push(p)
    else past.push(p)
  }
  const soonest = (a: Proposal, b: Proposal) => startOf(a) - startOf(b)
  return { mine: mine.sort(soonest), waiting: waiting.sort(soonest), agreed: agreed.sort(soonest), past }
}

type ProposalsProps = { proposals: Proposal[]; loading: boolean; members: SpaceMember[] | undefined; me: number | undefined; empty: ReactNode }

function Proposals({ proposals, loading, members, me, empty }: ProposalsProps) {
  const now = useNow()
  const answer = useAnswer()
  const [history, setHistory] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const { mine, waiting, agreed, past } = useMemo(() => sort(proposals, me, now), [proposals, me, now])
  const byId = useMemo(() => new Map(members?.map((m) => [m.user_id, m])), [members])
  useFlip(root, `${[mine, waiting, agreed].map((l) => l.map((p) => p.id).join()).join('|')}|${history}`)

  if (!proposals.length && !loading) return <div>{empty}</div>
  const nameOf = (id: number) => (id === me ? 'вы' : memberName(byId.get(id)))

  return (
    <div ref={root} className={s.groups}>
      {mine.length ? (
        <section data-flip="mine">
          <h2>Ждут вашего ответа</h2>
          <ul className={s.slips}>
            {mine.map((p) => (
              <Slip key={p.id} proposal={p} author={authorOf(p, byId.get(p.author_id))} />
            ))}
          </ul>
        </section>
      ) : null}

      {loading ? <Skeleton height="3rem" width="70%" /> : null}

      {agreed.length ? (
        <section data-flip="agreed">
          <h2>Договорились</h2>
          <ul>
            {agreed.map((p) => (
              <Line key={p.id} proposal={p} meta={`${whenLabel(p)}, ${p.assignee_id === me ? 'делаете вы' : `делает ${nameOf(p.assignee_id)}`}`}>
                {p.assignee_id !== me || p.google_event_id ? null : p.proposed_start ? (
                  <Button onClick={() => void answer(p, 'accepted', '', null)}>В календарь</Button>
                ) : (
                  <Button look="quiet" onClick={() => openPocket({ text: p.title })}>
                    Выбрать время
                  </Button>
                )}
              </Line>
            ))}
          </ul>
        </section>
      ) : null}

      {waiting.length ? (
        <section data-flip="waiting">
          <h2>Ждём ответа</h2>
          <ul>
            {waiting.map((p) => (
              <Line key={p.id} proposal={p} meta={`${whenLabel(p)}, ответит ${nameOf(p.assignee_id)}`} />
            ))}
          </ul>
        </section>
      ) : null}

      {past.length ? (
        <section data-flip="past">
          <button type="button" className={s.toggle} aria-expanded={history} onClick={() => setHistory((v) => !v)}>
            Прошлые предложения
            <span>{past.length}</span>
            <ChevronDown size={17} aria-hidden />
          </button>
          {history ? (
            <ul>
              {past.map((p) => (
                <Line key={p.id} proposal={p} quiet meta={`${p.status === 'declined' ? 'Отказ' : p.status === 'superseded' ? 'Снято: человек вышел' : whenLabel(p)}, исполнитель — ${nameOf(p.assignee_id)}`} />
              ))}
            </ul>
          ) : null}
        </section>
      ) : null}
    </div>
  )
}

/** Имя автора: из участников, а пока их нет — из самого предложения в списке. */
function authorOf(p: Proposal | PendingProposal, member: SpaceMember | undefined): Face {
  if (member) return { name: memberName(member), avatar: member.avatar_url ?? '' }
  return 'author_name' in p ? { name: p.author_name, avatar: p.author_avatar } : { name: memberName(undefined), avatar: '' }
}

function Line({ proposal: p, meta, quiet, children }: { proposal: Proposal; meta: string; quiet?: boolean; children?: ReactNode }) {
  return (
    <li className={cx(s.line, quiet && s.quiet)} data-flip={`p-${p.id}`}>
      <div>
        <h3>{p.title}</h3>
        <p className={s.meta}>{meta}</p>
        {p.description ? <p className={s.text}>{p.description}</p> : null}
        {p.assignee_note ? <p className={s.quote}>«{p.assignee_note}»</p> : null}
      </div>
      {children}
    </li>
  )
}

// ─── Участники ─────────────────────────────────────────────────────────────

type MembersProps = { members: SpaceMember[]; me: number | undefined; spaceId: number; spaceName: string; creator: number; coordinator: boolean }

function Members({ members, me, spaceId, spaceName, creator, coordinator }: MembersProps) {
  const go = useGo()
  const list = useRef<HTMLUListElement>(null)
  useFlip(list, members.map((m) => m.user_id).join())

  const attempt = async (work: () => Promise<unknown>, done: () => void) => {
    try {
      await work()
      done()
    } catch (e) {
      toastError(errorText(e))
    }
  }
  const remove = async (m: SpaceMember) => {
    const yes = await confirm({ title: `Убрать из пространства: ${memberName(m)}?`, text: 'Доступ закроется сразу. Вернуть можно новой ссылкой.', action: 'Убрать' })
    if (yes) await attempt(() => removeMember(spaceId, m.user_id), () => forgetMember(spaceId, m.user_id))
  }
  const quit = async () => {
    const yes = await confirm({ title: `Выйти из «${spaceName}»?`, text: 'Дела, которые уже в календаре, останутся. Вернуться можно по новой ссылке.', action: 'Выйти' })
    if (!yes || !me) return
    await attempt(
      () => removeMember(spaceId, me),
      () => {
        void go('/spaces', { replace: true }).then(() => forgetSpace(spaceId))
        toast(`Вы вышли из «${spaceName}»`)
      },
    )
  }
  const destroy = async () => {
    const yes = await confirm({
      title: `Удалить «${spaceName}»?`,
      text: 'Пространство и все предложения исчезнут у всех участников, вернуть их нельзя. Дела, которые уже в календарях, останутся.',
      action: 'Удалить',
    })
    if (!yes) return
    await attempt(
      () => deleteSpace(spaceId),
      () => {
        void go('/spaces', { replace: true }).then(() => forgetSpace(spaceId))
        toast(`«${spaceName}» удалено`)
      },
    )
  }

  return (
    <aside className={s.members} aria-labelledby="members-h">
      <h2 id="members-h">Участники</h2>
      <ul ref={list}>
        {members.map((m) => (
          <li key={m.user_id} data-flip={`m-${m.user_id}`}>
            <Avatar name={memberName(m)} src={m.avatar_url} size={36} />
            <div className={s.member}>
              <span>
                {memberName(m)}
                {m.user_id === me ? ' (вы)' : ''}
              </span>
              {m.role === 'member' ? null : <span className={s.role}>{roleOf(m.role).label.toLowerCase()}</span>}
            </div>
            {coordinator && m.user_id !== me && m.user_id !== creator ? (
              <IconButton label={`Убрать: ${memberName(m)}`} className={s.remove} onClick={() => void remove(m)}>
                <X size={17} aria-hidden />
              </IconButton>
            ) : null}
          </li>
        ))}
      </ul>
      {creator === me ? (
        <Button look="danger" className={s.leave} onClick={() => void destroy()}>
          Удалить пространство
        </Button>
      ) : (
        <Button look="danger" className={s.leave} onClick={() => void quit()}>
          Выйти из пространства
        </Button>
      )}
    </aside>
  )
}
