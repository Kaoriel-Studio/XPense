import type { SavingsGoal } from '../types'
import { plural } from './format'

export function activeGoals(goals: SavingsGoal[], keepId?: number | null) {
  return goals.filter((g) => !g.archived || g.id === keepId)
}

export function goalOptionLabel(g: SavingsGoal) {
  return g.kind === 'short' ? `${g.name} (на траты)` : g.name
}

export function daysUntil(iso: string) {
  const [y, m, d] = iso.split('-').map(Number)
  const due = Date.UTC(y, m - 1, d)
  const now = new Date()
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())
  return Math.round((due - today) / 86_400_000)
}

export function dueLabel(iso: string) {
  const n = daysUntil(iso)
  if (n < 0) return `срок прошёл ${-n} ${plural(-n, 'день', 'дня', 'дней')} назад`
  if (n === 0) return 'срок сегодня'
  return `через ${n} ${plural(n, 'день', 'дня', 'дней')}`
}
