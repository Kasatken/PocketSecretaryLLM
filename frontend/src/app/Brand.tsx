import { AppLink } from './nav'
import s from './Brand.module.css'

/** Кожаная нашивка на поясе — она же логотип. */
export const Brand = ({ to }: { to: string }) => (
  <AppLink to={to} end className={s.brand} aria-label="Карманный секретарь">
    <span>
      Карманный
      <br />
      секретарь
    </span>
  </AppLink>
)
