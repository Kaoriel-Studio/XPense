import { useMemo, useState, type FormEvent } from 'react'
import { api } from '../api'
import { TakeFrom, effectiveSource } from './TakeFrom'
import type { Allocation, AllocationInput, Income, Kind, Template } from '../types'
import { centsToInput, money, parseMoney, todayISO } from '../lib/format'
import { useData } from '../lib/store'
import { navigate } from '../lib/router'
import { activeGoals, goalOptionLabel } from '../lib/goals'
import { buildSuggestions } from '../lib/suggest'
import { Button, Field, FormError, Modal, Toggle } from './ui'
import { Icon } from './Icon'

export function IncomeModal({ income, onClose }: { income?: Income; onClose: () => void }) {
  const { mutate } = useData()
  const [title, setTitle] = useState(income?.title ?? '')
  const [amount, setAmount] = useState(income ? centsToInput(income.amount) : '')
  const [date, setDate] = useState(income?.date ?? todayISO())
  const [note, setNote] = useState(income?.note ?? '')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const suggestTitle = () => {
    const [, m, d] = date.split('-')
    return `Зарплата ${d}.${m}`
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const cents = parseMoney(amount)
    if (!cents || cents <= 0) return setError('Введите сумму больше нуля, например 4000 или 4 000,00')
    const body = { title: title.trim() || suggestTitle(), amount: cents, date, note }
    setBusy(true)
    const ok = await mutate(() => (income ? api.updateIncome(income.id, body) : api.createIncome(body)), income ? 'Доход обновлён' : 'Доход добавлен')
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={income ? 'Редактировать доход' : 'Новый доход'}
      icon="coins"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="gold" icon="check" type="submit" form="income-form" disabled={busy}>
            {income ? 'Сохранить' : 'Добавить доход'}
          </Button>
        </>
      }
    >
      <form id="income-form" onSubmit={submit} className="grid gap-4 sm:grid-cols-2">
        <div className="sm:col-span-2">
          <FormError message={error} />
        </div>
        <Field label="Название" hint={!title ? `Оставьте пустым — будет «${suggestTitle()}»` : undefined} className="sm:col-span-2">
          {(id) => <input id={id} className="pixel-input" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Зарплата 14.12" maxLength={100} />}
        </Field>
        <Field label="Сумма">
          {(id) => <input id={id} className="pixel-input money text-base" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="4000.00" required />}
        </Field>
        <Field label="Дата">
          {(id) => <input id={id} type="date" className="pixel-input" value={date} onChange={(e) => setDate(e.target.value)} required />}
        </Field>
        <Field label="Заметка (необязательно)" className="sm:col-span-2">
          {(id) => <textarea id={id} className="pixel-input min-h-16" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />}
        </Field>
      </form>
    </Modal>
  )
}

export function AllocationModal({ income, allocation, defaultKind = 'expense', onClose }: { income: Income; allocation?: Allocation; defaultKind?: Kind; onClose: () => void }) {
  const { categories, goals, incomes, mutate } = useData()
  const groups = useMemo(() => buildSuggestions(incomes).groups, [incomes])
  const [kind, setKind] = useState<Kind>(allocation?.kind ?? defaultKind)
  const [paid, setPaid] = useState(allocation?.paid ?? false)
  const [group, setGroup] = useState(allocation?.group_name ?? '')
  const [title, setTitle] = useState(allocation?.title ?? '')
  const [amount, setAmount] = useState(allocation ? centsToInput(allocation.amount) : '')
  const [categoryId, setCategoryId] = useState<number | null>(allocation?.category_id ?? null)
  const [goalId, setGoalId] = useState<number | null>(allocation?.savings_goal_id ?? activeGoals(goals)[0]?.id ?? null)
  const [note, setNote] = useState(allocation?.note ?? '')
  const [takeFrom, setTakeFrom] = useState<number | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const available = income.remaining + (allocation?.amount ?? 0)
  const cents = parseMoney(amount) ?? 0
  const after = available - cents
  const shortfall = Math.max(cents - available, 0)
  const source = effectiveSource(income, shortfall, takeFrom, allocation?.id)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (cents <= 0) return setError('Введите сумму больше нуля')
    if (shortfall > 0 && !source) return setError(`В этом доходе осталось только ${money(available)} — выберите, из какой статьи взять недостающее`)
    if (kind === 'expense' && !title.trim()) return setError('Укажите название расхода, например «Ипотека»')
    if (kind === 'savings' && !goalId) return setError('Выберите цель накоплений (создайте её на странице «Накопления»)')
    const body: AllocationInput = {
      kind,
      title: title.trim(),
      amount: cents,
      category_id: kind === 'expense' ? categoryId : null,
      savings_goal_id: kind === 'savings' ? goalId : null,
      note,
      paid: kind === 'savings' || paid,
      group_name: group.trim(),
      ...(source ? { take_from_id: source } : {}),
    }
    setBusy(true)
    const ok = await mutate(
      () => (allocation ? api.updateAllocation(allocation.id, body) : api.createAllocation(income.id, body)),
      allocation ? 'Сохранено' : kind === 'savings' ? 'Переведено в накопления (+XP)' : 'Статья добавлена',
    )
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={allocation ? 'Редактировать запись' : kind === 'savings' ? 'Перевод в накопления' : 'Новый расход'}
      icon={kind === 'savings' ? 'archive' : 'receipt'}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant={kind === 'savings' ? 'purple' : 'gold'} icon="check" type="submit" form="alloc-form" disabled={busy}>
            {allocation ? 'Сохранить' : kind === 'savings' ? 'Перевести' : 'Добавить расход'}
          </Button>
        </>
      }
    >
      <form id="alloc-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Toggle
            value={kind}
            onChange={setKind}
            options={[
              { value: 'expense', label: 'Расход', icon: 'receipt' },
              { value: 'savings', label: 'В накопления', icon: 'archive' },
            ]}
          />
          <span className="text-xs text-muted">
            Из дохода <span className="text-ink">{income.title}</span>
          </span>
        </div>

        <Field label={kind === 'savings' ? 'Название (необязательно)' : 'Название'}>
          {(id) => (
            <input
              id={id}
              className="pixel-input"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={kind === 'savings' ? 'В накопления: Подушка безопасности' : 'Ипотека'}
              maxLength={100}
            />
          )}
        </Field>

        <Field
          label="Сумма"
          hint={
            <span>
              Доступно: <span className="text-remain">{money(available)}</span>
              {cents > 0 && (
                <>
                  {' '}
                  → {after < 0 ? <span className="text-planned">возьмём {money(-after)} из другой статьи</span> : <>останется: <span className="text-remain">{money(after)}</span></>}
                </>
              )}
            </span>
          }
        >
          {(id) => (
            <div className="flex gap-2">
              <input id={id} className="pixel-input money text-base" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="0.00" required />
              <Button size="sm" variant="ghost" className="!h-10 shrink-0" onClick={() => setAmount(centsToInput(available))} disabled={available <= 0}>
                Всё
              </Button>
            </div>
          )}
        </Field>

        {kind === 'expense' ? (
          <Field label="Категория">
            {(id) => (
              <select id={id} className="pixel-input" value={categoryId ?? ''} onChange={(e) => setCategoryId(e.target.value ? Number(e.target.value) : null)}>
                <option value="">Без категории</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
        ) : goals.length === 0 ? (
          <div className="panel-inset flex flex-col items-start gap-2 p-3 text-sm text-muted">
            У вас пока нет целей накоплений.
            <Button
              size="sm"
              variant="purple"
              icon="plus"
              onClick={() => {
                onClose()
                navigate('savings', { new: 1 })
              }}
            >
              Создать цель
            </Button>
          </div>
        ) : (
          <Field label="Цель накоплений">
            {(id) => (
              <select id={id} className="pixel-input" value={goalId ?? ''} onChange={(e) => setGoalId(Number(e.target.value))}>
                {activeGoals(goals, goalId).map((g) => (
                  <option key={g.id} value={g.id}>
                    {goalOptionLabel(g)} — {money(g.balance)}
                    {g.target > 0 ? ` / ${money(g.target)}` : ''}
                  </option>
                ))}
              </select>
            )}
          </Field>
        )}

        <TakeFrom income={income} need={shortfall} excludeId={allocation?.id} value={source} onChange={setTakeFrom} />

        {kind === 'expense' && (
          <label className="panel-inset flex cursor-pointer items-center gap-3 p-3 text-sm">
            <input type="checkbox" className="h-4 w-4 accent-[var(--color-remain)]" checked={paid} onChange={(e) => setPaid(e.target.checked)} />
            <span>
              Уже потрачено
              <span className="block text-xs text-faint">Не отмечено — сумма лежит «в конверте» и ждёт траты. Отметить можно потом галочкой в списке.</span>
            </span>
          </label>
        )}

        <Field label="Группа (необязательно)" hint="Например, «Накопительный счёт» — статьи группы показываются вместе">
          {(id) => (
            <>
              <input id={id} className="pixel-input" list={`${id}-groups`} value={group} onChange={(e) => setGroup(e.target.value)} maxLength={60} />
              <datalist id={`${id}-groups`}>
                {groups.map((g) => (
                  <option key={g} value={g} aria-label={g} />
                ))}
              </datalist>
            </>
          )}
        </Field>

        <Field label="Заметка (необязательно)">
          {(id) => <input id={id} className="pixel-input" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />}
        </Field>
      </form>
    </Modal>
  )
}

interface DraftRow {
  key: number
  include: boolean
  kind: Kind
  title: string
  amount: string
  category_id: number | null
  savings_goal_id: number | null
  group_name: string
  fill_rest: boolean
}

const rowsFromTemplate = (t: Template | undefined): DraftRow[] =>
  (t?.items ?? []).map((it, i) => ({
    key: i,
    include: true,
    kind: it.kind,
    title: it.title,
    amount: centsToInput(it.amount),
    category_id: it.category_id,
    savings_goal_id: it.savings_goal_id,
    group_name: it.group_name,
    fill_rest: it.fill_rest,
  }))

export function ApplyTemplateModal({ income, onClose }: { income: Income; onClose: () => void }) {
  const { templates, categories, goals, mutate } = useData()
  const [templateId, setTemplateId] = useState<number | null>(templates[0]?.id ?? null)
  const [rows, setRows] = useState<DraftRow[]>(() => rowsFromTemplate(templates[0]))
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const pick = (id: number) => {
    setTemplateId(id)
    setRows(rowsFromTemplate(templates.find((t) => t.id === id)))
    setError(null)
  }
  const update = (key: number, patch: Partial<DraftRow>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)))

  const fixed = useMemo(() => rows.filter((r) => r.include && !r.fill_rest).reduce((s, r) => s + (parseMoney(r.amount) ?? 0), 0), [rows])
  const rest = Math.max(income.remaining - fixed, 0)
  const restRow = rows.find((r) => r.fill_rest && r.include)
  const total = fixed + (restRow ? rest : 0)
  const after = income.remaining - total

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const items: AllocationInput[] = []
    for (const r of rows.filter((row) => row.include)) {
      if (r.fill_rest) {
        if (rest > 0) items.push({ kind: r.kind, title: r.title, amount: rest, category_id: r.kind === 'expense' ? r.category_id : null, savings_goal_id: r.kind === 'savings' ? r.savings_goal_id : null, note: '', paid: r.kind === 'savings', group_name: r.group_name })
        continue
      }
      const cents = parseMoney(r.amount)
      if (!cents || cents <= 0) return setError(`Укажите сумму для «${r.title || 'перевода в накопления'}» или снимите галочку`)
      items.push({ kind: r.kind, title: r.title, amount: cents, category_id: r.kind === 'expense' ? r.category_id : null, savings_goal_id: r.kind === 'savings' ? r.savings_goal_id : null, note: '', paid: r.kind === 'savings', group_name: r.group_name })
    }
    if (items.length === 0) return setError('Выберите хотя бы один пункт')
    if (after < 0) return setError(`Это на ${money(-after)} больше, чем осталось в доходе`)
    setBusy(true)
    const ok = await mutate(() => api.createAllocations(income.id, items), `Добавлено пунктов: ${items.length}`)
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      wide
      onClose={onClose}
      title="Применить шаблон"
      icon="copy"
      footer={
        templates.length > 0 && (
          <>
            <span className="mr-auto text-sm">
              Итого <span className="money text-ink">{money(total)}</span> · Останется:{' '}
              <span className={`money ${after < 0 ? 'text-danger' : 'text-remain'}`}>{money(after)}</span>
            </span>
            <Button variant="ghost" onClick={onClose}>
              Отмена
            </Button>
            <Button variant="gold" icon="check" type="submit" form="apply-form" disabled={busy}>
              Применить
            </Button>
          </>
        )
      }
    >
      {templates.length === 0 ? (
        <div className="flex flex-col items-center gap-3 py-6 text-center text-sm text-muted">
          <Icon name="copy" size={36} className="text-faint" />
          Шаблонов пока нет. Сохраните повторяющийся набор распределений (ипотека, кредит, семья…) один раз и применяйте его к каждой зарплате.
          <Button
            variant="gold"
            icon="plus"
            onClick={() => {
              onClose()
              navigate('templates', { new: 1 })
            }}
          >
            Создать шаблон
          </Button>
        </div>
      ) : (
        <form id="apply-form" onSubmit={submit} className="flex flex-col gap-4">
          <FormError message={error} />
          <div className="flex flex-wrap items-end gap-3">
            <Field label="Шаблон" className="min-w-48 flex-1">
              {(id) => (
                <select id={id} className="pixel-input" value={templateId ?? ''} onChange={(e) => pick(Number(e.target.value))}>
                  {templates.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name} ({money(t.total)})
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <div className="text-sm text-muted">
              Не распределено в «<span className="text-ink">{income.title}</span>»: <span className="money text-remain">{money(income.remaining)}</span>
            </div>
          </div>
          <p className="text-xs text-faint">Суммы можно поправить перед сохранением — сам шаблон не изменится. Расходы добавятся «в конверты», потом отмечайте их галочкой.</p>
          <ul className="flex flex-col gap-2">
            {rows.map((r) => {
              const cat = categories.find((c) => c.id === r.category_id)
              const goal = goals.find((g) => g.id === r.savings_goal_id)
              return (
                <li key={r.key} className={`panel-inset flex flex-wrap items-center gap-3 p-2 ${r.include ? '' : 'opacity-50'}`}>
                  <input type="checkbox" className="h-4 w-4 accent-[var(--color-gold)]" checked={r.include} onChange={(e) => update(r.key, { include: e.target.checked })} aria-label={`Включить: ${r.title}`} />
                  <Icon name={r.kind === 'savings' ? 'archive' : (cat?.icon ?? 'receipt')} size={18} className={r.kind === 'savings' ? 'text-saved' : ''} />
                  <div className="min-w-32 flex-1">
                    <div className="truncate text-sm">{r.title || (goal ? `В накопления: ${goal.name}` : 'Перевод в накопления')}</div>
                    <div className="text-[11px] text-faint">
                      {r.kind === 'savings' ? (goal?.name ?? 'Цель удалена') : (cat?.name ?? 'Без категории')}
                      {r.group_name && ` · ${r.group_name}`}
                    </div>
                  </div>
                  {r.fill_rest ? (
                    <div className="w-32 text-right" title="Всё, что останется после остальных строк">
                      <div className="money text-sm text-remain">{money(r.include ? rest : 0)}</div>
                      <div className="text-[10px] text-faint">весь остаток</div>
                    </div>
                  ) : (
                    <input
                      className="pixel-input money !w-32 text-right"
                      inputMode="decimal"
                      value={r.amount}
                      onChange={(e) => update(r.key, { amount: e.target.value })}
                      placeholder="0"
                      aria-label={`Сумма: ${r.title}`}
                      disabled={!r.include}
                    />
                  )}
                </li>
              )
            })}
          </ul>
        </form>
      )}
    </Modal>
  )
}
