import { useEffect, useState, type FormEvent } from 'react'
import { api } from '../api'
import type { GoalKind, Income, SavingsGoal, SavingsTransaction, TxKind } from '../types'
import { centsToInput, formatDate, money, parseMoney, todayISO } from '../lib/format'
import { errorMessage, useData } from '../lib/store'
import { navigate } from '../lib/router'
import { Button, ConfirmModal, Empty, Field, FormError, IconButton, Modal, Spinner, Toggle } from './ui'
import { Icon } from './Icon'
import { ColorPicker, IconPicker } from './pickers'

export const outLabel = (goal: Pick<SavingsGoal, 'kind'>) => (goal.kind === 'short' ? 'Потратить' : 'Снять')

export function GoalModal({ goal, defaultKind = 'long', onClose }: { goal?: SavingsGoal; defaultKind?: GoalKind; onClose: () => void }) {
  const { mutate } = useData()
  const [name, setName] = useState(goal?.name ?? '')
  const [kind, setKind] = useState<GoalKind>(goal?.kind ?? defaultKind)
  const [target, setTarget] = useState(goal ? centsToInput(goal.target) : '')
  const [due, setDue] = useState(goal?.due_date ?? '')
  const [icon, setIcon] = useState(goal?.icon ?? (defaultKind === 'short' ? 'gift' : 'archive'))
  const [color, setColor] = useState(goal?.color ?? (defaultKind === 'short' ? '#38bdf8' : '#8b7cf6'))
  const [note, setNote] = useState(goal?.note ?? '')
  const [initial, setInitial] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return setError('Назовите цель, например «Подушка безопасности»')
    const t = target.trim() ? parseMoney(target) : 0
    if (t === null) return setError('Целевая сумма должна быть числом, например 10000')
    const start = initial.trim() ? parseMoney(initial) : 0
    if (start === null) return setError('«Уже накоплено» должно быть числом, например 50000')
    const body = { name: name.trim(), target: t, icon, color, note, kind, due_date: kind === 'short' ? due : '', archived: goal?.archived ?? false, ...(!goal && start > 0 ? { initial_balance: start } : {}) }
    setBusy(true)
    const ok = await mutate(() => (goal ? api.updateGoal(goal.id, body) : api.createGoal(body)), goal ? 'Цель обновлена' : 'Цель создана')
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={goal ? 'Редактировать цель' : 'Новая цель'}
      icon="archive"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="purple" icon="check" type="submit" form="goal-form" disabled={busy}>
            {goal ? 'Сохранить' : 'Создать цель'}
          </Button>
        </>
      }
    >
      <form id="goal-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <Field label="Тип">
          {() => (
            <div className="flex flex-col gap-2">
              <Toggle
                value={kind}
                onChange={setKind}
                options={[
                  { value: 'long', label: 'Накопления', icon: 'archive' },
                  { value: 'short', label: 'Резерв на трату', icon: 'hourglass' },
                ]}
              />
              <p className="text-xs text-faint">
                {kind === 'long'
                  ? 'Долгосрочные деньги: подушка, крупная покупка. Считаются в «Накоплено» и дают XP.'
                  : 'Деньги, отложенные под скорую трату: подарки, продление подписки, отпуск. Не считаются накоплениями и XP не дают.'}
              </p>
            </div>
          )}
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Название">
            {(id) => <input id={id} className="pixel-input" value={name} onChange={(e) => setName(e.target.value)} placeholder={kind === 'short' ? 'Новогодние подарки' : 'Подушка безопасности'} maxLength={60} required />}
          </Field>
          <Field label={kind === 'short' ? 'Сколько нужно' : 'Целевая сумма'} hint="Оставьте пустым, если суммы нет">
            {(id) => <input id={id} className="pixel-input money" inputMode="decimal" value={target} onChange={(e) => setTarget(e.target.value)} placeholder="10000" />}
          </Field>
        </div>
        {!goal && (
          <Field label="Уже накоплено (необязательно)" hint="Если копилка уже есть и в ней лежат деньги — запишется как пополнение «Начальный остаток» сегодняшним днём. Его потом можно поправить.">
            {(id) => <input id={id} className="pixel-input money sm:max-w-56" inputMode="decimal" value={initial} onChange={(e) => setInitial(e.target.value)} placeholder="0" />}
          </Field>
        )}
        {kind === 'short' && (
          <Field label="Когда потратить (необязательно)">
            {(id) => <input id={id} type="date" className="pixel-input sm:max-w-56" value={due} onChange={(e) => setDue(e.target.value)} />}
          </Field>
        )}
        <Field label="Иконка">{() => <IconPicker value={icon} color={color} onChange={setIcon} />}</Field>
        <Field label="Цвет">{() => <ColorPicker value={color} onChange={setColor} />}</Field>
        <Field label="Заметка (необязательно)">
          {(id) => <input id={id} className="pixel-input" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />}
        </Field>
      </form>
    </Modal>
  )
}

const incomeOn = (incomes: Income[], date: string) => (incomes.find((i) => i.date <= date) ?? incomes[0])?.id ?? 0

interface ExpenseDraft {
  title: string
  categoryId: number | null
  incomeId: number
}

function IncomeSelect({ value, onChange }: { value: number; onChange: (id: number) => void }) {
  const { incomes } = useData()
  return (
    <Field label="Доход" hint="Сумма дохода не изменится, расход попадёт в аналитику за его месяц">
      {(id) => (
        <select id={id} className="pixel-input" value={value} onChange={(e) => onChange(Number(e.target.value))}>
          {incomes.map((i) => (
            <option key={i.id} value={i.id}>
              {i.title} — {formatDate(i.date)}
            </option>
          ))}
        </select>
      )}
    </Field>
  )
}

function ExpenseFields({ draft, onChange }: { draft: ExpenseDraft; onChange: (d: ExpenseDraft) => void }) {
  const { categories } = useData()
  return (
    <>
      <Field label="На что потрачено">
        {(id) => <input id={id} className="pixel-input" value={draft.title} onChange={(e) => onChange({ ...draft, title: e.target.value })} placeholder="MacBook" maxLength={100} required />}
      </Field>
      <Field label="Категория">
        {(id) => (
          <select id={id} className="pixel-input" value={draft.categoryId ?? ''} onChange={(e) => onChange({ ...draft, categoryId: e.target.value ? Number(e.target.value) : null })}>
            <option value="">Без категории</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        )}
      </Field>
    </>
  )
}

function LinkModal({ tx, onClose }: { tx: SavingsTransaction; onClose: () => void }) {
  const { incomes, mutate } = useData()
  const [mode, setMode] = useState<'expense' | 'budget'>('expense')
  const [draft, setDraft] = useState<ExpenseDraft>({ title: tx.note.slice(0, 100), categoryId: null, incomeId: incomeOn(incomes, tx.date) })
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const title = mode === 'expense' ? draft.title.trim() : ''
    if (mode === 'expense' && !title) return setError('Укажите, на что потрачены деньги')
    setBusy(true)
    const ok = await mutate(
      () => api.linkWithdrawal(tx.id, { income_id: draft.incomeId, title, category_id: mode === 'expense' ? draft.categoryId : null }),
      mode === 'expense' ? 'Расход записан' : 'Деньги добавлены в остаток дохода',
    )
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={`Учесть снятие: ${money(tx.amount)}`}
      icon="receipt"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="gold" icon="check" type="submit" form="link-form" disabled={busy || !draft.incomeId}>
            Учесть
          </Button>
        </>
      }
    >
      <form id="link-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <Toggle
          value={mode}
          onChange={setMode}
          options={[
            { value: 'expense', label: 'Расход', icon: 'receipt' },
            { value: 'budget', label: 'В остаток дохода', icon: 'coins' },
          ]}
        />
        <p className="text-xs text-faint">
          {mode === 'expense' ? 'В доходе появится оплаченный расход.' : 'Для денег, которые вы переложили в бюджет, а не потратили.'} Баланс цели «{tx.goal_name}» не изменится.
        </p>
        {mode === 'expense' && <ExpenseFields draft={draft} onChange={setDraft} />}
        <IncomeSelect value={draft.incomeId} onChange={(incomeId) => setDraft({ ...draft, incomeId })} />
      </form>
    </Modal>
  )
}

export function TransactionModal({ goal, defaultKind = 'deposit', tx, onClose }: { goal: SavingsGoal; defaultKind?: TxKind; tx?: SavingsTransaction; onClose: () => void }) {
  const { incomes, mutate } = useData()
  const [kind, setKind] = useState<TxKind>(tx?.kind ?? defaultKind)
  const [amount, setAmount] = useState(tx ? centsToInput(tx.amount) : '')
  const [date, setDate] = useState(tx?.date ?? todayISO())
  const [note, setNote] = useState(tx?.note ?? '')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [track, setTrack] = useState(true)
  const [draft, setDraft] = useState<ExpenseDraft>({ title: '', categoryId: null, incomeId: 0 })
  const canTrack = !tx && kind === 'withdrawal' && incomes.length > 0
  const asExpense = canTrack && track
  const incomeId = draft.incomeId || incomeOn(incomes, date)
  const out = outLabel(goal)
  const available = goal.balance - (tx ? (tx.kind === 'deposit' ? tx.amount : -tx.amount) : 0)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const cents = parseMoney(amount)
    if (!cents || cents <= 0) return setError('Введите сумму больше нуля')
    if (kind === 'withdrawal' && cents > available) return setError(`Можно ${out.toLowerCase()} не больше ${money(Math.max(available, 0))}`)
    if (asExpense && !draft.title.trim()) return setError('Укажите, на что потрачены деньги')
    setBusy(true)
    const body = { kind, amount: cents, date, note }
    const ok = await mutate(
      () => {
        if (tx) return api.updateTransaction(tx.id, body)
        if (!asExpense) return api.createTransaction(goal.id, body)
        return api.goalToIncome(goal.id, { income_id: incomeId, new_envelope: draft.title.trim(), paid: true, category_id: draft.categoryId, amount: cents, date, note })
      },
      asExpense ? 'Расход записан' : tx ? 'Операция изменена' : kind === 'deposit' ? (goal.kind === 'long' ? 'Пополнение записано (+XP)' : 'Пополнение записано') : `${out}: записано`,
    )
    setBusy(false)
    if (ok) onClose()
  }

  const verb = kind === 'deposit' ? 'Пополнить' : out
  return (
    <Modal
      open
      onClose={onClose}
      title={tx ? `Изменить операцию: ${goal.name}` : `${verb}: ${goal.name}`}
      icon={kind === 'deposit' ? 'arrow-down' : 'arrow-up'}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant={kind === 'deposit' ? 'purple' : 'red'} icon="check" type="submit" form="tx-form" disabled={busy}>
            {tx ? 'Сохранить' : verb}
          </Button>
        </>
      }
    >
      <form id="tx-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <Toggle
          value={kind}
          onChange={setKind}
          options={[
            { value: 'deposit', label: 'Пополнение', icon: 'arrow-down' },
            { value: 'withdrawal', label: goal.kind === 'short' ? 'Трата' : 'Снятие', icon: 'arrow-up' },
          ]}
        />
        {kind === 'deposit' && !tx && (
          <p className="text-xs text-faint">
            Это отдельное пополнение — например, деньги, которые уже лежали на счёте. Чтобы перевести деньги из зарплаты, используйте «В накопления» в карточке дохода.
          </p>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Сумма" hint={`Баланс: ${money(goal.balance)}`}>
            {(id) => <input id={id} className="pixel-input money text-base" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="0" required autoFocus />}
          </Field>
          <Field label="Дата">
            {(id) => <input id={id} type="date" className="pixel-input" value={date} onChange={(e) => setDate(e.target.value)} required />}
          </Field>
        </div>
        {canTrack && (
          <label className="panel-inset flex cursor-pointer items-center gap-3 p-3 text-sm">
            <input type="checkbox" className="h-4 w-4 accent-[var(--color-remain)]" checked={track} onChange={(e) => setTrack(e.target.checked)} />
            <span>
              Записать в расходы
              <span className="block text-xs text-faint">Покупка появится в доходе и в аналитике. Не отмечено — деньги просто уйдут из цели.</span>
            </span>
          </label>
        )}
        {asExpense && (
          <>
            <ExpenseFields draft={draft} onChange={setDraft} />
            <IncomeSelect value={incomeId} onChange={(id) => setDraft({ ...draft, incomeId: id })} />
          </>
        )}
        <Field label="Заметка (необязательно)">
          {(id) => (
            <input
              id={id}
              className="pixel-input"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder={kind === 'withdrawal' ? (goal.kind === 'short' ? 'Купил подарок маме' : 'Ремонт машины') : 'Уже было на счёте'}
              maxLength={500}
            />
          )}
        </Field>
      </form>
    </Modal>
  )
}

export function TransferModal({ goal, onClose }: { goal: SavingsGoal; onClose: () => void }) {
  const { goals, incomes, mutate } = useData()
  const targets = goals.filter((g) => !g.archived && g.id !== goal.id)
  const envelopes = incomes.flatMap((i) => i.allocations.filter((a) => a.kind === 'expense' && !a.paid))
  const firstGoal = targets.find((g) => g.kind === 'long') ?? targets[0]
  const [to, setTo] = useState(firstGoal ? `goal:${firstGoal.id}` : envelopes[0] ? `envelope:${envelopes[0].id}` : incomes[0] ? `income:${incomes[0].id}` : '')
  const [amount, setAmount] = useState(centsToInput(goal.balance))
  const [date, setDate] = useState(todayISO())
  const [note, setNote] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const cents = parseMoney(amount)
    if (!cents || cents <= 0) return setError('Введите сумму больше нуля')
    if (cents > goal.balance) return setError(`Можно перевести не больше ${money(goal.balance)}`)
    setBusy(true)
    const [type, rawId] = to.split(':')
    const id = Number(rawId)
    const body = { amount: cents, date, note }
    const ok = await mutate(() => {
      if (type === 'goal') return api.transferSavings(goal.id, { to_goal_id: id, ...body })
      return api.goalToIncome(goal.id, type === 'envelope' ? { envelope_id: id, ...body } : { income_id: id, ...body })
    }, 'Деньги переведены')
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={`Перевести: ${goal.name}`}
      icon="arrow-right"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="gold" icon="check" type="submit" form="transfer-form" disabled={busy || !to}>
            Перевести
          </Button>
        </>
      }
    >
      <form id="transfer-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <p className="text-xs text-faint">Деньги переедут в другую цель, конверт или остаток дохода и не посчитаются потраченными. Сумма дохода не изменится.</p>
        <Field label="Куда">
          {(id) => (
            <select id={id} className="pixel-input" value={to} onChange={(e) => setTo(e.target.value)}>
              {targets.length > 0 && (
                <optgroup label="Цели">
                  {targets.map((g) => (
                    <option key={g.id} value={`goal:${g.id}`}>
                      {g.name} — {g.kind === 'short' ? 'резерв' : 'накопления'}, {money(g.balance)}
                    </option>
                  ))}
                </optgroup>
              )}
              {envelopes.length > 0 && (
                <optgroup label="Конверты">
                  {envelopes.map((a) => (
                    <option key={a.id} value={`envelope:${a.id}`}>
                      {a.title} — {money(a.amount)}, {a.income_title}
                    </option>
                  ))}
                </optgroup>
              )}
              {incomes.length > 0 && (
                <optgroup label="Остаток дохода">
                  {incomes.map((i) => (
                    <option key={i.id} value={`income:${i.id}`}>
                      {i.title} — {formatDate(i.date)}
                    </option>
                  ))}
                </optgroup>
              )}
            </select>
          )}
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Сумма" hint={`Доступно: ${money(goal.balance)}`}>
            {(id) => <input id={id} className="pixel-input money text-base" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="0" required />}
          </Field>
          <Field label="Дата">
            {(id) => <input id={id} type="date" className="pixel-input" value={date} onChange={(e) => setDate(e.target.value)} required />}
          </Field>
        </div>
        <Field label="Заметка (необязательно)">
          {(id) => <input id={id} className="pixel-input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="Остаток после покупки" maxLength={400} />}
        </Field>
      </form>
    </Modal>
  )
}

export function TxList({ txs, goals, showGoal = false, onNavigate }: { txs: SavingsTransaction[]; goals: SavingsGoal[]; showGoal?: boolean; onNavigate?: () => void }) {
  const { incomes, mutate } = useData()
  const [linking, setLinking] = useState<SavingsTransaction | null>(null)
  const [editing, setEditing] = useState<SavingsTransaction | null>(null)
  const [confirm, setConfirm] = useState<SavingsTransaction | null>(null)
  const goalOf = (t: SavingsTransaction) => goals.find((g) => g.id === t.goal_id)
  const editGoal = editing && goalOf(editing)

  return (
    <>
      <ul className="flex flex-col divide-y-2 divide-edge">
        {txs.map((t) => {
          const g = goalOf(t)
          const what = t.transfer || (t.income_id && !t.allocation_id) ? 'Перевод' : t.kind === 'deposit' ? 'Пополнение' : g?.kind === 'short' ? 'Трата' : 'Снятие'
          return (
            <li key={t.id} className="flex items-center gap-3 py-2">
              <Icon name={t.kind === 'deposit' ? 'arrow-down' : 'arrow-up'} size={18} className={t.kind === 'deposit' ? 'text-remain' : 'text-spent'} />
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm">
                  {showGoal && <span className="text-ink">{t.goal_name} · </span>}
                  <span className={showGoal ? 'text-muted' : ''}>{t.note || what}</span>
                </div>
                <div className="flex flex-wrap gap-x-2 text-[11px] text-faint">
                  <span>{formatDate(t.date)}</span>
                  {t.income_id ? (
                    <button
                      type="button"
                      className="cursor-pointer text-saved underline-offset-2 hover:underline"
                      onClick={() => {
                        onNavigate?.()
                        navigate('income', { open: t.income_id! })
                      }}
                    >
                      {t.kind === 'deposit' ? 'из' : 'в'} «{t.income_title}»
                    </button>
                  ) : (
                    <span>вручную</span>
                  )}
                  {t.kind === 'withdrawal' && !t.transfer && !t.income_id && incomes.length > 0 && (
                    <button type="button" className="cursor-pointer text-gold underline-offset-2 hover:underline" onClick={() => setLinking(t)}>
                      Учесть как расход
                    </button>
                  )}
                </div>
              </div>
              <span className={`money text-sm ${t.kind === 'deposit' ? 'text-remain' : 'text-spent'}`}>
                {t.kind === 'deposit' ? '+' : '−'}
                {money(t.amount)}
              </span>
              {t.allocation_id ? (
                <span className="flex w-[4.5rem] justify-end pr-2 text-faint" title="Перевод из зарплаты — меняется в карточке дохода">
                  <Icon name="coins" size={16} />
                </span>
              ) : (
                <span className="flex w-[4.5rem] justify-end">
                  {!t.transfer && !t.income_id && <IconButton icon="pencil" label="Изменить операцию" onClick={() => setEditing(t)} />}
                  <IconButton icon="trash" label="Удалить операцию" onClick={() => setConfirm(t)} />
                </span>
              )}
            </li>
          )
        })}
      </ul>
      {linking && <LinkModal tx={linking} onClose={() => setLinking(null)} />}
      {editing && editGoal && <TransactionModal goal={editGoal} tx={editing} onClose={() => setEditing(null)} />}
      <ConfirmModal
        open={!!confirm}
        title="Удалить операцию?"
        message={confirm && `Удалить ${confirm.transfer ? 'перевод (в обеих целях)' : confirm.income_id ? 'перевод в бюджет' : confirm.kind === 'deposit' ? 'пополнение' : 'снятие'} на ${money(confirm.amount)} из «${confirm.goal_name}»${confirm.note ? ` («${confirm.note}»)` : ''}?`}
        onClose={() => setConfirm(null)}
        onConfirm={async () => {
          const c = confirm!
          setConfirm(null)
          await mutate(() => api.deleteTransaction(c.id), 'Операция удалена')
        }}
      />
    </>
  )
}

export function GoalLogModal({ goal, onClose }: { goal: SavingsGoal; onClose: () => void }) {
  const { goals, version } = useData()
  const [txs, setTxs] = useState<SavingsTransaction[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let live = true
    api
      .goalTransactions(goal.id)
      .then((t) => live && setTxs(t))
      .catch((e) => live && setError(errorMessage(e)))
    return () => {
      live = false
    }
  }, [goal.id, version])

  return (
    <Modal open wide onClose={onClose} title={`${goal.name} — операции`} icon="script">
      <p className="mb-3 text-xs text-faint">Ручные пополнения и снятия можно изменить или удалить. Переводы из зарплаты меняются в карточке дохода.</p>
      <FormError message={error} />
      {!txs ? <Spinner /> : txs.length === 0 ? <Empty icon="script" title="Операций пока нет" /> : <TxList txs={txs} goals={goals} onNavigate={onClose} />}
    </Modal>
  )
}
