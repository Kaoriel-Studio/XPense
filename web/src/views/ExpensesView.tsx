import { useEffect, useMemo, useState } from 'react'
import { api } from '../api'
import type { Allocation } from '../types'
import { errorMessage, useData } from '../lib/store'
import { navigate } from '../lib/router'
import { formatDate, money, plural } from '../lib/format'
import { Badge, COLORS, ConfirmModal, Empty, FormError, IconButton, PageHeader, Panel, Spinner, Toggle } from '../components/ui'
import { Chest, Icon } from '../components/Icon'
import { AllocationModal } from '../components/IncomeForms'
import { PaidToggle } from '../components/IncomeCard'

type KindFilter = 'all' | 'expense' | 'planned' | 'savings'

export function ExpensesView() {
  const { categories, incomes, version, mutate } = useData()
  const [kind, setKind] = useState<KindFilter>('expense')
  const [categoryId, setCategoryId] = useState<string>('')
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [rows, setRows] = useState<Allocation[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [editing, setEditing] = useState<Allocation | null>(null)
  const [deleting, setDeleting] = useState<Allocation | null>(null)

  useEffect(() => {
    const t = window.setTimeout(() => setDebounced(query.trim()), 250)
    return () => window.clearTimeout(t)
  }, [query])

  useEffect(() => {
    let live = true
    api
      .allocations({
        kind: kind === 'all' ? undefined : kind === 'planned' ? 'expense' : kind,
        paid: kind === 'planned' ? 0 : undefined,
        category_id: kind !== 'savings' && categoryId !== '' ? Number(categoryId) : undefined,
        q: debounced,
        limit: 1000,
      })
      .then((r) => {
        if (!live) return
        setRows(r)
        setError(null)
      })
      .catch((e) => live && setError(errorMessage(e)))
    return () => {
      live = false
    }
  }, [kind, categoryId, debounced, version])

  const total = useMemo(() => (rows ?? []).reduce((s, r) => s + r.amount, 0), [rows])
  const editingIncome = editing ? incomes.find((i) => i.id === editing.income_id) : undefined

  return (
    <>
      <PageHeader title="Расходы" subtitle="Все статьи и переводы в накопления по всем доходам. Галочка — потрачено." icon="receipt" />

      <Panel>
        <div className="mb-4 flex flex-wrap items-center gap-3">
          <Toggle
            value={kind}
            onChange={setKind}
            options={[
              { value: 'expense', label: 'Расходы' },
              { value: 'planned', label: 'В конвертах' },
              { value: 'savings', label: 'В накопления' },
              { value: 'all', label: 'Все' },
            ]}
          />
          {kind !== 'savings' && (
            <select className="pixel-input sm:!w-auto sm:min-w-40" value={categoryId} onChange={(e) => setCategoryId(e.target.value)} aria-label="Категория">
              <option value="">Все категории</option>
              <option value="0">Без категории</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          )}
          <div className="relative min-w-48 flex-1">
            <Icon name="search" size={16} className="absolute top-1/2 left-3 -translate-y-1/2 text-faint" />
            <input className="pixel-input !pl-9" placeholder="Поиск…" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="Поиск расходов" />
          </div>
        </div>

        <FormError message={error} />
        {!rows ? (
          <Spinner />
        ) : rows.length === 0 ? (
          <Empty icon="receipt" title="Здесь пока пусто">
            <p className="text-sm text-faint">Расходы добавляются в карточке дохода.</p>
          </Empty>
        ) : (
          <>
            <div className="mb-2 flex justify-between px-1 text-xs text-muted">
              <span>
                {rows.length} {plural(rows.length, 'запись', 'записи', 'записей')}
              </span>
              <span>
                Итого <span className="money text-sm text-ink">{money(total)}</span>
              </span>
            </div>
            <ul className="flex flex-col divide-y-2 divide-edge">
              {rows.map((a) => (
                <li key={a.id} className="grid grid-cols-[auto_1fr_auto] items-center gap-x-3 py-2.5 sm:grid-cols-[6.5rem_auto_1fr_auto]">
                  <span className="hidden text-xs text-muted sm:block">{formatDate(a.income_date)}</span>
                  {a.kind === 'savings' ? (
                    <Chest size={22} />
                  ) : (
                    <span className="flex items-center gap-2">
                      <PaidToggle paid={a.paid} label={`${a.title}: потрачено`} onClick={() => mutate(() => api.setPaid(a.id, !a.paid))} />
                      <span className="hidden sm:inline" style={{ color: a.category_color ?? '#94a3b8' }}>
                        <Icon name={a.category_icon ?? 'receipt'} size={20} />
                      </span>
                    </span>
                  )}
                  <div className="min-w-0">
                    <div className="truncate text-sm">{a.title}</div>
                    <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-faint">
                      {a.kind === 'savings' ? (
                        <Badge color={COLORS.saved} icon="archive">
                          {a.savings_goal_name ?? 'Цель удалена'}
                        </Badge>
                      ) : (
                        <Badge color={a.category_color} icon={a.category_icon}>
                          {a.category_name ?? 'Без категории'}
                        </Badge>
                      )}
                      <button type="button" className="cursor-pointer truncate hover:text-ink" onClick={() => navigate('income', { open: a.income_id })}>
                        из «{a.income_title}»
                      </button>
                      <span className="sm:hidden">· {formatDate(a.income_date)}</span>
                    </div>
                  </div>
                  <div className="flex flex-col items-end sm:flex-row sm:items-center sm:gap-3">
                    <span className={`money text-sm whitespace-nowrap ${a.kind === 'savings' ? 'text-saved' : a.paid ? 'text-spent' : 'text-planned'}`}>{money(a.amount)}</span>
                    <div className="-mr-1.5 flex sm:mr-0">
                      <IconButton icon="pencil" label={`Изменить: ${a.title}`} onClick={() => setEditing(a)} />
                      <IconButton icon="trash" label={`Удалить: ${a.title}`} onClick={() => setDeleting(a)} />
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          </>
        )}
      </Panel>

      {editing && editingIncome && <AllocationModal income={editingIncome} allocation={editing} onClose={() => setEditing(null)} />}
      <ConfirmModal
        open={!!deleting}
        title="Удалить запись?"
        message={deleting && `Удалить «${deleting.title}» (${money(deleting.amount)}) из «${deleting.income_title}»?`}
        onClose={() => setDeleting(null)}
        onConfirm={async () => {
          const d = deleting!
          setDeleting(null)
          await mutate(() => api.deleteAllocation(d.id), 'Запись удалена')
        }}
      />
    </>
  )
}
