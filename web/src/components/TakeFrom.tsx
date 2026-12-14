import type { Allocation, Income } from '../types'
import { money } from '../lib/format'

export function fundingSources(income: Income, need: number, excludeId?: number) {
  return income.allocations
    .filter((a) => a.id !== excludeId && a.amount >= need && !(a.kind === 'expense' && a.paid))
    .toSorted((a, b) => Number(b.kind === 'savings') - Number(a.kind === 'savings') || b.amount - a.amount)
}

export function effectiveSource(income: Income, need: number, chosen: number | null, excludeId?: number): number | null {
  if (need <= 0) return null
  const sources = fundingSources(income, need, excludeId)
  return sources.some((s) => s.id === chosen) ? chosen : (sources[0]?.id ?? null)
}

export function TakeFrom({
  income,
  need,
  excludeId,
  value,
  onChange,
  compact = false,
}: {
  income: Income
  need: number
  excludeId?: number
  value: number | null
  onChange: (id: number | null) => void
  compact?: boolean
}) {
  const sources: Allocation[] = need > 0 ? fundingSources(income, need, excludeId) : []

  if (need <= 0) return null
  if (sources.length === 0)
    return (
      <p className={`text-danger ${compact ? 'text-[11px]' : 'panel-inset p-3 text-sm'}`}>
        Не хватает {money(need)}, и ни в одной статье нет столько свободных денег. Уменьшите сумму или другие статьи.
      </p>
    )
  return (
    <div className={compact ? 'flex flex-wrap items-center gap-2 text-[11px]' : 'panel-inset flex flex-col gap-2 p-3 text-sm'}>
      <span className="text-planned">
        В доходе не хватает <span className="money">{money(need)}</span> — взять из:
      </span>
      <select className={`pixel-input ${compact ? '!h-8 !w-auto !py-0 text-xs' : ''}`} value={value ?? ''} onChange={(e) => onChange(Number(e.target.value))} aria-label="Откуда взять недостающее">
        {sources.map((s) => (
          <option key={s.id} value={s.id}>
            {s.title} ({money(s.amount)} → {money(s.amount - need)}){s.amount === need ? ' — уберётся' : ''}
          </option>
        ))}
      </select>
      {!compact && <span className="text-xs text-faint">Сумма этой статьи уменьшится; для накоплений деньги вернутся из цели.</span>}
    </div>
  )
}
