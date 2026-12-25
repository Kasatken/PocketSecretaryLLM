/** Идея без даты: её время ещё не пришло. */
export type Idea = { id: string; body: string; color_id: string; tag: string; created_at: string }

const TONES = [10, 9, 6, 3, 7, 5, 2, 11]

/** «Поменять резину #быт» → текст и метка. У одной метки всегда один цвет: по нему идеи и различают. */
export function parseIdea(text: string, known: Pick<Idea, 'tag' | 'color_id'>[] = []): { body: string; tag: string; color_id: string } {
  const found = text.match(/(?:^|\s)#([\p{L}\p{N}_-]{1,40})/u)
  const tag = found ? found[1].charAt(0).toUpperCase() + found[1].slice(1).replace(/_/g, ' ') : ''
  const body = (found ? text.replace(found[0], ' ') : text).replace(/\s+/g, ' ').trim()
  if (!tag) return { body, tag, color_id: '10' }
  const same = known.find((i) => i.tag.toLowerCase() === tag.toLowerCase())
  const hash = [...tag.toLowerCase()].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 7)
  return { body, tag: same?.tag ?? tag, color_id: same?.color_id ?? String(TONES[hash % TONES.length]) }
}
