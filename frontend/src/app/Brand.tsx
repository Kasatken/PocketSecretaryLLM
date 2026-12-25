import mark from '../assets/mark.webp'
import { AppLink } from './nav'
import s from './Brand.module.css'

export const Brand = ({ to }: { to: string }) => (
  <AppLink to={to} end className={s.brand}>
    <img src={mark} alt="" width={36} height={36} />
    <span>Карманный секретарь</span>
  </AppLink>
)
