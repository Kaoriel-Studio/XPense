import { describe, expect, it } from 'vitest'
import type { Allocation, Income } from '../types'
import { effectiveSource, fundingSources } from './TakeFrom'

const item = (id: number, kind: 'expense' | 'savings', amount: number, paid: boolean): Allocation => ({
  id,
  income_id: 1,
  income_title: '',
  income_date: '',
  kind,
  title: `#${id}`,
  amount,
  category_id: null,
  category_name: null,
  category_icon: null,
  category_color: null,
  savings_goal_id: null,
  savings_goal_name: null,
  note: '',
  paid,
  group_name: '',
}) as Allocation

const income = {
  id: 1,
  allocations: [item(1, 'expense', 50000, true), item(2, 'expense', 20000, false), item(3, 'savings', 10000, true), item(4, 'savings', 40000, true)],
} as Income

describe('fundingSources', () => {
  it('skips spent expenses and too-small items, savings first then biggest', () => {
    expect(fundingSources(income, 15000).map((a) => a.id)).toEqual([4, 2])
  })

  it('excludes the item being edited', () => {
    expect(fundingSources(income, 15000, 4).map((a) => a.id)).toEqual([2])
  })
})

describe('effectiveSource', () => {
  it('is null when nothing is missing', () => {
    expect(effectiveSource(income, 0, 4)).toBeNull()
  })

  it('keeps a valid choice and replaces an invalid one with the default', () => {
    expect(effectiveSource(income, 15000, 2)).toBe(2)
    expect(effectiveSource(income, 15000, 1)).toBe(4)
    expect(effectiveSource(income, 30000, 2)).toBe(4)
  })

  it('is null when no item can cover the shortfall', () => {
    expect(effectiveSource(income, 90000, null)).toBeNull()
  })
})
