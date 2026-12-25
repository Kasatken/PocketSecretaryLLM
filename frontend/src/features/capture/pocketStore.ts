import { createStore } from '../../lib/store'
import type { Slot } from './draft'

type Pocket = { open: boolean; text: string; slot: Slot | null; /** Меняется при каждой просьбе показать поле ввода. */ call: number }

/** Недописанное дело переживает перезагрузку и поход в Google за доступом к календарю. */
const KEY = 'pocket-text'

export const pocket = createStore<Pocket>({ open: false, text: sessionStorage.getItem(KEY) ?? '', slot: null, call: 0 })

pocket.subscribe(() => {
  const { text } = pocket.get()
  if (text) sessionStorage.setItem(KEY, text)
  else sessionStorage.removeItem(KEY)
})

/** Открыть быстрый ввод из любого места: с готовым днём и временем или с текстом. */
export function openPocket(o: { slot?: Slot | null; text?: string } = {}) {
  pocket.set((p) => ({ open: true, text: o.text ?? p.text, slot: o.slot ?? null, call: p.call + 1 }))
}

export function closePocket() {
  pocket.set((p) => ({ ...p, open: false, slot: null }))
}

export const setPocketText = (text: string) => pocket.set((p) => ({ ...p, text }))
export const dropSlot = () => pocket.set((p) => ({ ...p, slot: null }))
