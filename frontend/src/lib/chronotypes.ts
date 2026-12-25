/** Значения `chronotype` в API и подписи для UI. */
export const CHRONOTYPE_OPTIONS = [
  { value: '', label: 'По-разному' },
  { value: 'morning', label: 'Утром, до 12' },
  { value: 'midday', label: 'Днём, с 12 до 17' },
  { value: 'evening', label: 'Вечером, с 17 до 22' },
  { value: 'night', label: 'Ночью, после 22' },
  { value: 'balanced', label: 'Одинаково весь день' },
] as const

export function chronotypeLabel(value: string | undefined | null): string {
  const v = (value ?? '').trim().toLowerCase()
  if (!v) return ''
  const row = CHRONOTYPE_OPTIONS.find((o) => o.value === v)
  return row?.label ?? ''
}
