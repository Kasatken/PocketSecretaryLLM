import type { ReactNode } from 'react'
import { Brand } from '../app/Brand'
import s from './PublicHeader.module.css'

/** Шапка страниц, открытых без входа. */
export const PublicHeader = ({ children }: { children?: ReactNode }) => (
  <header className={s.header}>
    <Brand to="/" />
    {children}
  </header>
)
