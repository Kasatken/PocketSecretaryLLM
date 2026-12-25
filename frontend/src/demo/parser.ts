import type { Parsed } from '../features/capture/capture'
import './wasm_exec.js'

/**
 * Демо понимает фразы ровно так же, как сервер: это тот же код backend/quickadd, собранный для браузера.
 * Своей упрощённой копии здесь нет намеренно — она отставала и не знала даже «30 декабря».
 * Пересобрать после правок в разборе: npm run demo:parser.
 */
type GoRuntime = { importObject: WebAssembly.Imports; run: (i: WebAssembly.Instance) => Promise<void> }
type Browser = typeof globalThis & {
  Go: new () => GoRuntime
  quickaddParse: (text: string, y: number, m: number, d: number, h: number, min: number) => Parsed
}

export async function startParser(bytes: BufferSource): Promise<(text: string, now?: Date) => Parsed> {
  const g = globalThis as Browser
  const go = new g.Go()
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject)
  void go.run(instance) // работает, пока открыта страница
  return (text, now = new Date()) => g.quickaddParse(text, now.getFullYear(), now.getMonth() + 1, now.getDate(), now.getHours(), now.getMinutes())
}
