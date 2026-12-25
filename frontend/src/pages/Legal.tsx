import type { ReactNode } from 'react'
import { PublicHeader } from './PublicHeader'
import s from './Legal.module.css'

/** Юридический документ: спокойная колонка текста. */
export function Legal({ title, updated, children }: { title: string; updated: string; children: ReactNode }) {
  return (
    <>
      <PublicHeader />
      <article className={s.article} data-paper>
        <h1>{title}</h1>
        <p className={s.updated}>{updated}</p>
        {children}
      </article>
    </>
  )
}
