import { useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { api } from '../api'
import { TakeFrom, effectiveSource } from './TakeFrom'
import type { Allocation, Income, Kind } from '../types'
import { formatDate, money, parseMoney, plural } from '../lib/format'
import { useData } from '../lib/store'
import { navigate } from '../lib/router'
import { buildSuggestions } from '../lib/suggest'
import { Badge, Button, COLORS, ConfirmModal, IconButton, Legend, SegmentBar } from './ui'
import { Chest, Icon } from './Icon'
import { AllocationModal, ApplyTemplateModal, IncomeModal } from './IncomeForms'
import { TemplateModal, type TemplateSeed } from './TemplateForms'

type Dialog =
  | { type: 'edit' }
  | { type: 'delete' }
  | { type: 'alloc'; kind: Kind; allocation?: Allocation }
  | { type: 'deleteAlloc'; allocation: Allocation }
  | { type: 'template' }
  | { type: 'saveTemplate'; seed: TemplateSeed }

export function incomeSegments(i: { spent: number; planned: number; saved: number; reserved: number; remaining: number }) {
  return [
    { value: i.spent, color: COLORS.spent, label: 'Потрачено' },
    { value: i.planned, color: COLORS.planned, label: 'В конвертах' },
    { value: i.reserved, color: COLORS.reserve, label: 'Резерв на траты' },
    { value: i.saved, color: COLORS.saved, label: 'Накоплено' },
    { value: Math.max(i.remaining, 0), color: COLORS.remain, label: 'Не распределено' },
  ]
}

function groupAllocations(list: Allocation[]) {
  const groups = new Map<string, Allocation[]>()
  for (const a of list) groups.set(a.group_name, [...(groups.get(a.group_name) ?? []), a])
  const ungrouped = groups.get('') ?? []
  groups.delete('')
  return { ungrouped, groups: [...groups.entries()] }
}

export function IncomeCard({ income, defaultOpen = false }: { income: Income; defaultOpen?: boolean }) {
  const { mutate } = useData()
  const [open, setOpen] = useState(defaultOpen)
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const close = () => setDialog(null)
  const segs = incomeSegments(income)
  const full = income.remaining === 0
  const { ungrouped, groups } = useMemo(() => groupAllocations(income.allocations), [income.allocations])
  const unpaidCount = income.allocations.filter((a) => a.kind === 'expense' && !a.paid).length

  const row = (a: Allocation) => (
    <AllocationRow
      key={a.id}
      a={a}
      onEdit={() => setDialog({ type: 'alloc', kind: a.kind, allocation: a })}
      onDelete={() => setDialog({ type: 'deleteAlloc', allocation: a })}
      onTogglePaid={() => mutate(() => api.setPaid(a.id, !a.paid))}
    />
  )

  return (
    <article className="panel" id={`income-${income.id}`}>
      <button type="button" onClick={() => setOpen((o) => !o)} className="flex w-full cursor-pointer items-start gap-2 p-3 text-left sm:gap-3 sm:p-4" aria-expanded={open}>
        <div className="hidden h-11 w-11 shrink-0 items-center justify-center bg-panel-2 text-gold shadow-[inset_0_-4px_0_rgb(0_0_0/0.3)] sm:flex">
          <Icon name="coins" size={26} />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <h3 className="truncate text-lg font-semibold leading-tight">{income.title}</h3>
              <p className="text-xs text-muted">
                {formatDate(income.date)} · {income.allocations.length} {plural(income.allocations.length, 'статья', 'статьи', 'статей')}
                {unpaidCount > 0 && <span className="text-planned"> · {unpaidCount} в конвертах</span>}
              </p>
            </div>
            <div className="text-right">
              <div className="money text-lg font-semibold text-gold">{money(income.amount)}</div>
              <div className={`money text-xs ${full ? 'text-faint' : 'text-remain'}`}>{full ? 'Распределено полностью' : `не распределено ${money(income.remaining)}`}</div>
            </div>
          </div>
          <div className="mt-3">
            <SegmentBar segments={segs} total={income.amount + income.topup} />
          </div>
        </div>
        <Icon name={open ? 'chevron-up' : 'chevron-down'} size={20} className="mt-3 text-muted" />
      </button>

      {open && (
        <div className="animate-pop border-t-4 border-edge px-3 pt-4 pb-4 sm:px-4">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
            <Metric label="Получено" value={income.amount} className="text-gold" />
            <Metric label="Потрачено" value={income.spent} className="text-spent" />
            <Metric label="В конвертах" value={income.planned} className="text-planned" />
            <Metric label="Резерв на траты" value={income.reserved} className="text-reserve" />
            <Metric label="Накоплено" value={income.saved} className="text-saved" />
            <Metric label="Не распределено" value={income.remaining} className="text-remain" />
          </div>
          <div className="mt-3">
            <Legend items={segs} total={income.amount + income.topup} />
          </div>
          {income.topup > 0 && (
            <p className="mt-2 text-xs text-muted">
              Добавлено из целей: <span className="money text-saved">{money(income.topup)}</span>
            </p>
          )}
          {income.note && <p className="mt-3 text-xs text-muted">«{income.note}»</p>}

          <div className="mt-4 grid grid-cols-2 gap-2 sm:flex sm:flex-wrap">
            <Button size="sm" variant="gold" icon="plus" className="w-full sm:w-auto" onClick={() => setDialog({ type: 'alloc', kind: 'expense' })}>
              Статья
            </Button>
            <Button size="sm" variant="purple" icon="archive" className="w-full sm:w-auto" onClick={() => setDialog({ type: 'alloc', kind: 'savings' })}>
              В накопления
            </Button>
            <Button size="sm" icon="copy" className="col-span-2 w-full sm:w-auto" onClick={() => setDialog({ type: 'template' })} disabled={full}>
              Шаблон
            </Button>
          </div>

          <ul className="mt-4 flex flex-col divide-y-2 divide-edge">
            {income.allocations.length === 0 && <li className="py-4 text-center text-sm text-faint">Пока ничего не распределено — добавьте статьи ниже или примените шаблон.</li>}
            {ungrouped.map(row)}
          </ul>
          {groups.map(([name, items]) => {
            const total = items.reduce((s, a) => s + a.amount, 0)
            const waiting = items.filter((a) => a.kind === 'expense' && !a.paid).reduce((s, a) => s + a.amount, 0)
            return (
              <section key={name} className="panel-inset mt-3 px-3 pt-2 pb-1">
                <header className="flex flex-wrap items-baseline justify-between gap-2 border-b-2 border-edge pb-1.5">
                  <h4 className="flex items-center gap-1.5 font-pixel text-sm text-ink">
                    <Icon name="bulletlist" size={16} className="text-gold" />
                    {name}
                  </h4>
                  <span className="text-xs text-muted">
                    <span className="money text-ink">{money(total)}</span>
                    {waiting > 0 && <span className="text-planned"> · в конвертах {money(waiting)}</span>}
                  </span>
                </header>
                <ul className="flex flex-col divide-y-2 divide-edge">{items.map(row)}</ul>
              </section>
            )
          })}

          {!full && <QuickAdd income={income} />}

          <div className="mt-4 flex flex-wrap justify-end gap-1 border-t-2 border-edge pt-3">
            <IconButton icon="chart" label="Аналитика по этому доходу" onClick={() => navigate('analytics', { income: income.id })} />
            {income.allocations.length > 0 && (
              <IconButton
                icon="save"
                label="Сохранить как шаблон"
                onClick={() =>
                  setDialog({
                    type: 'saveTemplate',
                    seed: {
                      name: '',
                      items: income.allocations
                        .filter((a) => a.kind === 'expense' || a.savings_goal_id !== null)
                        .map((a) => ({ kind: a.kind, title: a.title, amount: a.amount, category_id: a.category_id, savings_goal_id: a.savings_goal_id, group_name: a.group_name, fill_rest: false })),
                    },
                  })
                }
              />
            )}
            <IconButton icon="pencil" label="Редактировать доход" onClick={() => setDialog({ type: 'edit' })} />
            <IconButton icon="trash" label="Удалить доход" className="hover:!text-danger" onClick={() => setDialog({ type: 'delete' })} />
          </div>
        </div>
      )}

      {dialog?.type === 'edit' && <IncomeModal income={income} onClose={close} />}
      {dialog?.type === 'alloc' && <AllocationModal income={income} allocation={dialog.allocation} defaultKind={dialog.kind} onClose={close} />}
      {dialog?.type === 'template' && <ApplyTemplateModal income={income} onClose={close} />}
      {dialog?.type === 'saveTemplate' && <TemplateModal seed={dialog.seed} onClose={close} />}
      <ConfirmModal
        open={dialog?.type === 'delete'}
        title="Удалить доход?"
        message={
          <>
            Удалить «<b className="text-ink">{income.title}</b>» и все его статьи ({income.allocations.length})? Переводы в накопления из этого дохода тоже будут удалены из целей.
          </>
        }
        onClose={close}
        onConfirm={async () => {
          close()
          await mutate(() => api.deleteIncome(income.id), 'Доход удалён')
        }}
      />
      <ConfirmModal
        open={dialog?.type === 'deleteAlloc'}
        title="Удалить статью?"
        message={dialog?.type === 'deleteAlloc' && `Удалить «${dialog.allocation.title}» (${money(dialog.allocation.amount)})? Сумма вернётся в нераспределённый остаток.`}
        onClose={close}
        onConfirm={async () => {
          if (dialog?.type !== 'deleteAlloc') return
          const id = dialog.allocation.id
          close()
          await mutate(() => api.deleteAllocation(id), 'Статья удалена')
        }}
      />
    </article>
  )
}

export function PaidToggle({ paid, onClick, label }: { paid: boolean; onClick: () => void; label: string }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={paid}
      aria-label={label}
      title={paid ? 'Потрачено — нажмите, чтобы вернуть в конверт' : 'В конверте — нажмите, когда потратите'}
      onClick={onClick}
      className={`flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center active:translate-y-[1px] ${
        paid ? 'bg-remain text-[#06281a] shadow-[inset_0_-3px_0_var(--color-remain-dark)]' : 'bg-bg-deep text-transparent shadow-[inset_0_0_0_2px_var(--color-planned)] hover:text-planned'
      }`}
    >
      <Icon name="check" size={16} />
    </button>
  )
}

export function AllocationRow({ a, onEdit, onDelete, onTogglePaid, extra }: { a: Allocation; onEdit: () => void; onDelete: () => void; onTogglePaid: () => void; extra?: ReactNode }) {
  const waiting = a.kind === 'expense' && !a.paid
  return (
    <li className="flex items-center gap-2.5 py-2 sm:gap-3">
      {a.kind === 'savings' ? (
        <span className="flex h-6 w-6 shrink-0 items-center justify-center">
          <Chest size={20} />
        </span>
      ) : (
        <PaidToggle paid={a.paid} onClick={onTogglePaid} label={`${a.title}: потрачено`} />
      )}
      {a.kind === 'expense' && (
        <span className="hidden sm:inline" style={{ color: a.category_color ?? '#94a3b8' }}>
          <Icon name={a.category_icon ?? 'receipt'} size={18} />
        </span>
      )}
      <div className="min-w-0 flex-1">
        <div className={`truncate text-sm ${a.kind === 'expense' && a.paid ? 'text-muted' : ''}`}>{a.title}</div>
        <div className="mt-0.5 flex flex-wrap items-center gap-1">
          {a.kind === 'savings' ? (
            <Badge color={COLORS.saved} icon="archive">
              {a.savings_goal_name ?? 'Накопления (цель удалена)'}
            </Badge>
          ) : (
            a.category_name && (
              <Badge color={a.category_color} icon={a.category_icon}>
                {a.category_name}
              </Badge>
            )
          )}
          {waiting && <span className="font-pixel text-[11px] text-planned">в конверте</span>}
          {extra}
          {a.note && <span className="truncate text-[11px] text-faint">{a.note}</span>}
        </div>
      </div>
      <span className={`money text-sm ${a.kind === 'savings' ? 'text-saved' : waiting ? 'text-planned' : 'text-spent'}`}>{money(a.amount)}</span>
      <div className="flex">
        <IconButton icon="pencil" label={`Изменить: ${a.title}`} onClick={onEdit} />
        <IconButton icon="trash" label={`Удалить: ${a.title}`} onClick={onDelete} />
      </div>
    </li>
  )
}

function QuickAdd({ income }: { income: Income }) {
  const { incomes, categories, goals, mutate } = useData()
  const sug = useMemo(() => buildSuggestions(incomes), [incomes])
  const [title, setTitle] = useState('')
  const [amount, setAmount] = useState('')
  const [group, setGroup] = useState('')
  const [paid, setPaid] = useState(false)
  const [takeFrom, setTakeFrom] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const titleId = `quick-title-${income.id}`
  const listId = `quick-titles-${income.id}`
  const groupListId = `quick-groups-${income.id}`

  const key = title.trim().toLowerCase()
  const known = sug.byTitle.get(key)
  const goalMatch = goals.find((g) => g.name.toLowerCase() === key)
  const kind: Kind = known?.kind ?? (goalMatch ? 'savings' : 'expense')
  const goalId = known?.kind === 'savings' ? known.savings_goal_id : (goalMatch?.id ?? null)
  const category = categories.find((c) => c.id === known?.category_id)
  const goal = goals.find((g) => g.id === goalId)
  const cents = parseMoney(amount)
  const shortfall = Math.max((cents ?? 0) - income.remaining, 0)
  const source = effectiveSource(income, shortfall, takeFrom)
  const canAdd = !busy && !!key && !!cents && (kind === 'expense' || !!goalId) && (shortfall === 0 || !!source)

  const onTitle = (v: string) => {
    setTitle(v)
    const k = sug.byTitle.get(v.trim().toLowerCase())
    if (k) {
      setGroup(k.group_name)
      if (!amount) setAmount(String(k.amount / 100))
    }
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!canAdd || !cents) return
    setBusy(true)
    const ok = await mutate(
      () =>
        api.createAllocation(income.id, {
          kind,
          title: title.trim(),
          amount: cents,
          category_id: kind === 'expense' ? (known?.category_id ?? null) : null,
          savings_goal_id: kind === 'savings' ? goalId : null,
          note: '',
          paid: kind === 'savings' || paid,
          group_name: group.trim(),
          ...(source ? { take_from_id: source } : {}),
        }),
      kind === 'savings' ? 'Переведено в накопления (+XP)' : undefined,
    )
    setBusy(false)
    if (ok) {
      setTitle('')
      setAmount('')
      setPaid(false)
      document.getElementById(titleId)?.focus()
    }
  }

  return (
    <form onSubmit={submit} className="mt-3 border-t-2 border-dashed border-panel-3 pt-3">
      <div className="label mb-1.5 !text-[11px]">Быстрое добавление</div>
      <div className="grid grid-cols-[1fr_7rem] gap-2 sm:grid-cols-[1fr_8rem_10rem_auto_auto] sm:items-center">
        <input id={titleId} className="pixel-input col-span-2 sm:col-span-1" list={listId} value={title} onChange={(e) => onTitle(e.target.value)} placeholder="Название, например «Ипотека»" aria-label="Название статьи" maxLength={100} />
        <input className="pixel-input money text-right" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="Сумма" aria-label="Сумма" />
        <input className="pixel-input" list={groupListId} value={group} onChange={(e) => setGroup(e.target.value)} placeholder="Группа" aria-label="Группа (необязательно)" maxLength={60} />
        <label className="flex cursor-pointer items-center gap-1.5 font-pixel text-xs text-muted" title="Отметить сразу как потраченное">
          <input type="checkbox" className="h-4 w-4 accent-[var(--color-remain)]" checked={kind === 'savings' || paid} disabled={kind === 'savings'} onChange={(e) => setPaid(e.target.checked)} />
          потрачено
        </label>
        <Button type="submit" size="sm" variant="gold" icon="plus" className="!h-10" disabled={!canAdd} aria-label="Добавить статью">
          <span className="sm:hidden">Добавить</span>
        </Button>
      </div>
      <div className="mt-1.5">
        <TakeFrom income={income} need={shortfall} value={source} onChange={setTakeFrom} compact />
      </div>
      <p className="mt-1 min-h-4 text-[11px] text-faint">
        {kind === 'savings' && goal ? (
          <>
            → перевод в цель <span className="text-saved">{goal.name}</span>
          </>
        ) : known ? (
          <>
            → как в прошлый раз{category && <>: {category.name}</>}
            {known.group_name && <> · группа «{known.group_name}»</>}
          </>
        ) : (
          'Enter — добавить. Если ввести название цели накоплений, это будет перевод в неё.'
        )}
      </p>
      <datalist id={listId}>
        {[...new Set([...sug.titles, ...goals.filter((g) => !g.archived).map((g) => g.name)])].map((t) => (
          <option key={t} value={t} aria-label={t} />
        ))}
      </datalist>
      <datalist id={groupListId}>
        {sug.groups.map((g) => (
          <option key={g} value={g} aria-label={g} />
        ))}
      </datalist>
    </form>
  )
}

function Metric({ label, value, className }: { label: string; value: number; className: string }) {
  return (
    <div className="panel-inset px-3 py-2">
      <div className="label !text-[11px]">{label}</div>
      <div className={`money truncate text-base font-semibold ${className}`}>{money(value)}</div>
    </div>
  )
}
