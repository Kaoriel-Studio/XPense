import type { Allocation, Income } from '../types'

export interface Suggestions {
  byTitle: Map<string, Allocation>
  titles: string[]
  groups: string[]
}

export function buildSuggestions(incomes: Income[]): Suggestions {
  const byTitle = new Map<string, Allocation>()
  const groups = new Set<string>()
  for (const inc of incomes) {
    for (const a of inc.allocations) {
      const key = a.title.trim().toLowerCase()
      if (!byTitle.has(key)) byTitle.set(key, a)
      if (a.group_name) groups.add(a.group_name)
    }
  }
  return {
    byTitle,
    titles: [...byTitle.values()].map((a) => a.title),
    groups: [...groups].toSorted((a, b) => a.localeCompare(b, 'ru')),
  }
}
