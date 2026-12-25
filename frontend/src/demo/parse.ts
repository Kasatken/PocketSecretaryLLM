import type { Parsed } from '../features/capture/capture'
import { startParser } from './parser'
import wasm from './quickadd.wasm?url'

const parser = fetch(wasm)
  .then((r) => r.arrayBuffer())
  .then(startParser)
parser.catch(() => undefined) // ошибку покажет сам разбор, когда о нём попросят

export const parseDemo = async (text: string): Promise<Parsed> => (await parser)(text)
