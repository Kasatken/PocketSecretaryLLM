import { useState, type FormEvent } from 'react'
import { errorText } from '../../api/client'
import { useGo } from '../../app/nav'
import { Button, Segmented, TextField } from '../../ui'
import { Dialog } from '../../ui/Dialog'
import { createSpace } from './api'
import { addSpace } from './store'
import { TYPES } from './words'
import s from './forms.module.css'

export function CreateDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const go = useGo()
  const [name, setName] = useState('')
  const [type, setType] = useState<(typeof TYPES)[number]['value']>('personal')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return setError('Назовите пространство.')
    setBusy(true)
    setError(null)
    try {
      const space = await createSpace(name.trim(), type)
      addSpace({ ...space, members: 1, faces: [] })
      setName('')
      onClose()
      void go(`/spaces/${space.id}?invite`) // следующий шаг всегда один — позвать людей
    } catch (err) {
      setError(errorText(err, 'Пространство не создалось.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} label="Новое пространство">
      <form className={s.form} onSubmit={submit}>
        <h2>Новое пространство</h2>
        <TextField label="Название" value={name} placeholder="Например, «Семья» или «Ремонт»" maxLength={200} autoComplete="off" data-autofocus error={error} onChange={(e) => setName(e.target.value)} />
        <Segmented label="Для чего" value={type} options={TYPES} onChange={setType} />
        <div className={s.actions}>
          <Button onClick={onClose}>Отмена</Button>
          <Button look="primary" type="submit" busy={busy}>
            Создать
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
