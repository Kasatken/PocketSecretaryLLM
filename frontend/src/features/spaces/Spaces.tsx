import { Plus } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { AppLink } from '../../app/nav'
import { useFlip } from '../../motion/flip'
import { sharedName } from '../../motion/viewTransition'
import { Button, Empty, Skeleton } from '../../ui'
import { CreateDialog } from './CreateDialog'
import { Faces } from './Faces'
import { JoinDialog } from './JoinDialog'
import { Slip } from './Slip'
import { loadPending, loadSpaces, usePending, useSpaces } from './store'
import s from './Spaces.module.css'

export default function Spaces() {
  const { list, error } = useSpaces()
  const pending = usePending()
  const [params, setParams] = useSearchParams()
  const [creating, setCreating] = useState(false)
  /** null — окна нет, '' — попросить ссылку, иначе — приглашение из адреса. */
  const [joining, setJoining] = useState<string | null>(null)
  const rows = useRef<HTMLUListElement>(null)
  useFlip(rows, `${list?.map((x) => x.id).join()}|${pending.map((p) => p.id).join()}`)

  useEffect(() => {
    void loadSpaces()
    void loadPending()
  }, [])

  const invited = params.get('token')
  useEffect(() => {
    if (!invited) return
    setJoining(invited)
    setParams({}, { replace: true })
  }, [invited, setParams])

  return (
    <>
      <header className={s.head}>
        <div>
          <h1>Вместе</h1>
          <p>Предлагайте дела близким и коллегам. В календарь попадает только то, на что согласились.</p>
        </div>
        {list?.length ? (
          <div className={s.buttons}>
            <Button look="quiet" onClick={() => setJoining('')}>
              У меня есть ссылка
            </Button>
            <Button onClick={() => setCreating(true)}>
              <Plus size={17} strokeWidth={2.4} aria-hidden />
              Пространство
            </Button>
          </div>
        ) : null}
      </header>

      {!list ? (
        error ? (
          <Empty title="Пространства не загрузились" action={<Button onClick={() => void loadSpaces()}>Повторить</Button>}>
            {error}
          </Empty>
        ) : (
          <div className={s.loading}>
            <Skeleton height="4.5rem" />
            <Skeleton height="4.5rem" />
          </div>
        )
      ) : list.length ? (
        <ul ref={rows} className={s.list}>
          {list.map((space) => {
            const slips = pending.filter((p) => p.space_id === space.id)
            return (
              <li key={space.id} className={s.space} data-flip={`s-${space.id}`}>
                <div className={s.about}>
                  <h2 className="vt-title" style={{ viewTransitionName: sharedName('space', String(space.id)) }}>
                    <AppLink to={`/spaces/${space.id}`}>{space.name}</AppLink>
                  </h2>
                  <Faces faces={space.faces} total={space.members} />
                </div>
                {slips.length ? (
                  <ul className={s.slips} aria-label="Ждут вашего ответа">
                    {slips.map((p) => (
                      <Slip key={p.id} proposal={p} author={{ name: p.author_name, avatar: p.author_avatar }} />
                    ))}
                  </ul>
                ) : (
                  <p className={s.calm}>Новых предложений нет</p>
                )}
              </li>
            )
          })}
        </ul>
      ) : (
        <Empty
          title="Здесь дела, которые вы делаете не в одиночку"
          action={
            <div className={s.buttons}>
              <Button look="primary" onClick={() => setCreating(true)}>
                Создать пространство
              </Button>
              <Button look="quiet" onClick={() => setJoining('')}>
                У меня есть ссылка
              </Button>
            </div>
          }
        >
          Создайте пространство для семьи или команды и отправьте ссылку. Дальше предлагайте друг другу дела: принятое само встанет в календарь.
        </Empty>
      )}

      <CreateDialog open={creating} onClose={() => setCreating(false)} />
      <JoinDialog token={joining} onClose={() => setJoining(null)} />
    </>
  )
}
