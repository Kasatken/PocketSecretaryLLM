import { HOUR, addDays, dayKey, fromKey, minutesOf, startOfDay } from '../../lib/dates'

/** Событие, как его присылает сервер. */
export type ApiEvent = {
  id: string
  title: string
  start: string
  end: string
  all_day: boolean
  /** Даты события на весь день; end_day не включается. */
  day?: string
  end_day?: string
  color_id?: string
  completed?: boolean
  is_break?: boolean
  recurring?: boolean
  space_proposal_id?: string
}

/** Откуда дело, если оно пришло из совместного пространства. */
export type FromSpace = {
  proposalId: number
  spaceId: number
  spaceName: string
  author: string
  avatar: string
  /** false — предложение принято, но в Google его пока нет. */
  synced: boolean
}

export type CalEvent = {
  id: string
  title: string
  start: Date
  end: Date
  allDay: boolean
  /** Номер цвета Google, 0 — без цвета. */
  tone: number
  done: boolean
  isBreak: boolean
  recurring: boolean
  proposalId?: number
  space?: FromSpace
}

export function toEvent(raw: ApiEvent): CalEvent {
  const allDay = raw.all_day
  const title = raw.title || 'Без названия'
  const isBreak = raw.is_break === true || /^\s*☕/u.test(title)
  const proposalId = Number.parseInt(raw.space_proposal_id ?? '', 10)
  const tone = Number.parseInt(raw.color_id ?? '', 10)
  return {
    id: raw.id,
    title: isBreak ? title.replace(/^\s*☕\uFE0F?\s*/u, '') || 'Перерыв' : title,
    // Для события на весь день важны даты, а не моменты: полночь UTC в Москве — это 03:00.
    start: allDay && raw.day ? fromKey(raw.day) : new Date(raw.start),
    end: allDay && raw.end_day ? fromKey(raw.end_day) : new Date(raw.end),
    allDay,
    tone: tone >= 1 && tone <= 11 ? tone : 0,
    done: raw.completed === true,
    isBreak,
    recurring: raw.recurring === true,
    proposalId: proposalId > 0 ? proposalId : undefined,
  }
}

/** Дни, которых касается событие. Закончилось ровно в полночь — следующий день не задет. */
export function daysOf(e: CalEvent): string[] {
  const out: string[] = []
  const last = Math.max(e.end.getTime() - 1, e.start.getTime())
  for (let d = startOfDay(e.start); d.getTime() <= last && out.length < 400; d = addDays(d, 1)) out.push(dayKey(d))
  return out
}

/** Сначала дела на весь день, затем по времени, при равенстве — длинные раньше. */
export function byTime(a: CalEvent, b: CalEvent): number {
  if (a.allDay !== b.allDay) return a.allDay ? -1 : 1
  return a.start.getTime() - b.start.getTime() || b.end.getTime() - a.end.getTime() || a.id.localeCompare(b.id)
}

/** Слот из пространства, для которого в Google ещё нет события: ни отметить, ни перенести его нельзя. */
export const isGhost = (e: CalEvent) => e.space?.synced === false

export const minutesLong = (e: CalEvent) => Math.max(0, Math.round((e.end.getTime() - e.start.getTime()) / 60_000))

export const toneVar = (tone: number) => `var(--tone-${tone})`

// ─── Дела из пространств ───────────────────────────────────────────────────

export type Overlay = {
  proposal_id: number
  space_id: number
  space_name: string
  author_display_name: string
  author_avatar_url: string
  title: string
  proposed_start: string
  proposed_end: string
  google_event_id: string
}

/**
 * Помечает события, выросшие из предложений, и добавляет «призраков» — принятые предложения,
 * которым не нашлось события в календаре.
 *
 * Если событие у предложения было, но в календаре его нет, человек сам удалил или перенёс его за пределы
 * экрана — возвращать его призраком нельзя.
 */
export function withSpaces(events: CalEvent[], overlays: Overlay[]): CalEvent[] {
  if (!overlays.length) return events
  const left = new Map(overlays.map((o) => [o.proposal_id, o]))
  const byGoogleId = new Map(overlays.filter((o) => o.google_event_id).map((o) => [bareId(o.google_event_id), o]))

  const marked = events.map((e) => {
    const o = (e.proposalId && left.get(e.proposalId)) || byGoogleId.get(bareId(e.id))
    if (!o || !left.delete(o.proposal_id)) return e
    return { ...e, space: spaceOf(o, true) }
  })
  for (const o of left.values()) {
    if (o.google_event_id) continue
    marked.push({
      id: `space-proposal-${o.proposal_id}`,
      title: o.title,
      start: new Date(o.proposed_start),
      end: new Date(o.proposed_end),
      allDay: false,
      tone: 9,
      done: false,
      isBreak: false,
      recurring: false,
      proposalId: o.proposal_id,
      space: spaceOf(o, false),
    })
  }
  return marked
}

const bareId = (id: string) => id.trim().replace(/@google\.com$/i, '')

function spaceOf(o: Overlay, synced: boolean): FromSpace {
  return {
    proposalId: o.proposal_id,
    spaceId: o.space_id,
    spaceName: o.space_name,
    author: o.author_display_name,
    avatar: o.author_avatar_url,
    synced,
  }
}

// ─── Раскладка пересечений ─────────────────────────────────────────────────

export type Placed = { event: CalEvent; column: number; columns: number }

/**
 * Раскладывает пересекающиеся события по колонкам, чтобы ни одно не закрывало другое.
 * Ширина делится только внутри группы, которая действительно пересекается.
 */
export function columnsFor(events: CalEvent[]): Placed[] {
  const sorted = [...events].sort(byTime)
  const out: Placed[] = []
  let cluster: Placed[] = []
  let clusterEnd = -Infinity
  let ends: number[] = []

  const close = () => {
    for (const p of cluster) p.columns = ends.length
    out.push(...cluster)
    cluster = []
    ends = []
    clusterEnd = -Infinity
  }
  for (const event of sorted) {
    const start = event.start.getTime()
    // Совсем короткие события рисуются выше своей длительности — учитываем это, чтобы подписи не слиплись.
    const end = Math.max(event.end.getTime(), start + HOUR / 3)
    if (start >= clusterEnd) close()
    let column = ends.findIndex((e) => e <= start)
    if (column < 0) column = ends.push(end) - 1
    else ends[column] = end
    clusterEnd = Math.max(clusterEnd, end)
    cluster.push({ event, column, columns: 1 })
  }
  close()
  return out
}

/** Часть события внутри одного дня, в минутах от полуночи. */
export function slice(e: CalEvent, day: Date): { from: number; to: number } {
  const start = startOfDay(day)
  const end = addDays(start, 1)
  // По часам на стене, а не разницей в миллисекундах: в день перевода часов она врёт на час.
  return { from: e.start <= start ? 0 : minutesOf(e.start), to: e.end >= end ? 24 * 60 : minutesOf(e.end) }
}

/** Правка дела. day/endDay — перенос дела «на весь день»; endDay не включается. */
export type Change = { title?: string; start?: Date; end?: Date; tone?: number; day?: string; endDay?: string }

/** Как правка выглядит на экране. Поля, которых не касались, сюда не попадают: { ...дело, start: undefined } — это дело без даты. */
export function onScreen(c: Change): Partial<CalEvent> {
  return {
    ...(c.title !== undefined && { title: c.title }),
    ...(c.tone !== undefined && { tone: c.tone }),
    ...(c.start && c.end && { start: c.start, end: c.end, allDay: false }),
    ...(c.day && c.endDay && { start: fromKey(c.day), end: fromKey(c.endDay) }),
  }
}
