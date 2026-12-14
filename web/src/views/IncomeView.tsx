import { useEffect, useMemo, useState } from 'react'
import { useData } from '../lib/store'
import { money, monthLabel } from '../lib/format'
import { Button, Empty, PageHeader } from '../components/ui'
import { Icon } from '../components/Icon'
import { IncomeCard } from '../components/IncomeCard'
import { IncomeModal } from '../components/IncomeForms'

export function IncomeView({ params }: { params: URLSearchParams }) {
  const { incomes } = useData()
  const [adding, setAdding] = useState(params.has('new'))
  const [query, setQuery] = useState('')
  const [onlyOpen, setOnlyOpen] = useState(false)
  const openId = Number(params.get('open') ?? 0)

  useEffect(() => {
    if (openId) document.getElementById(`income-${openId}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }, [openId])

  const groups = useMemo(() => {
    const q = query.trim().toLowerCase()
    const list = incomes.filter(
      (i) =>
        (!onlyOpen || i.remaining > 0) &&
        (!q || i.title.toLowerCase().includes(q) || i.note.toLowerCase().includes(q) || i.allocations.some((a) => a.title.toLowerCase().includes(q))),
    )
    const map = new Map<string, typeof list>()
    for (const i of list) {
      const key = i.date.slice(0, 7)
      map.set(key, [...(map.get(key) ?? []), i])
    }
    return [...map.entries()]
  }, [incomes, query, onlyOpen])

  return (
    <>
      <PageHeader
        title="Доходы"
        subtitle="Каждая зарплата со своими расходами, накоплениями и остатком"
        icon="coins"
        actions={
          <Button variant="gold" icon="plus" onClick={() => setAdding(true)}>
            Добавить доход
          </Button>
        }
      />

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div className="relative min-w-56 flex-1">
          <Icon name="search" size={16} className="absolute top-1/2 left-3 -translate-y-1/2 text-faint" />
          <input className="pixel-input !pl-9" placeholder="Поиск по доходам и записям…" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="Поиск доходов" />
        </div>
        <label className="flex cursor-pointer items-center gap-2 font-pixel text-sm text-muted">
          <input type="checkbox" className="h-4 w-4 accent-[var(--color-gold)]" checked={onlyOpen} onChange={(e) => setOnlyOpen(e.target.checked)} />
          Только с остатком
        </label>
      </div>

      {groups.length === 0 ? (
        <div className="panel">
          <Empty icon="coins" title={incomes.length ? 'Ничего не найдено' : 'Доходов пока нет'}>
            {!incomes.length && (
              <Button variant="gold" icon="plus" onClick={() => setAdding(true)}>
                Добавить первую зарплату
              </Button>
            )}
          </Empty>
        </div>
      ) : (
        groups.map(([month, list]) => {
          const received = list.reduce((s, i) => s + i.amount, 0)
          const left = list.reduce((s, i) => s + i.remaining, 0)
          return (
            <section key={month} className="mb-6">
              <h2 className="mb-2 flex flex-wrap items-baseline gap-x-3 px-1 text-lg font-semibold">
                {monthLabel(`${month}-01`)}
                <span className="font-mono text-xs font-normal text-muted">
                  получено {money(received)} · осталось {money(left)}
                </span>
              </h2>
              <div className="flex flex-col gap-3">
                {list.map((i) => (
                  <IncomeCard key={i.id} income={i} defaultOpen={i.id === openId} />
                ))}
              </div>
            </section>
          )
        })
      )}
      {adding && <IncomeModal onClose={() => setAdding(false)} />}
    </>
  )
}
