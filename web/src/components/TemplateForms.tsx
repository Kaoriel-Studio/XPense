import { useState, type FormEvent } from 'react'
import { api } from '../api'
import { activeGoals, goalOptionLabel } from '../lib/goals'
import type { Category, Kind, Template, TemplateInput } from '../types'
import { centsToInput, money, parseMoney } from '../lib/format'
import { useData } from '../lib/store'
import { Button, Field, FormError, IconButton, Modal } from './ui'
import { ColorPicker, IconPicker } from './pickers'

interface Row {
  key: number
  kind: Kind
  title: string
  amount: string
  category_id: number | null
  savings_goal_id: number | null
  group_name: string
  fill_rest: boolean
}

export interface TemplateSeed {
  name: string
  items: { kind: Kind; title: string; amount: number; category_id: number | null; savings_goal_id: number | null; group_name: string; fill_rest?: boolean }[]
}

let rowKey = 0

export function TemplateModal({ template, seed, onClose }: { template?: Template; seed?: TemplateSeed; onClose: () => void }) {
  const { categories, goals, mutate } = useData()
  const source = template ?? seed
  const [name, setName] = useState(source?.name ?? '')
  const [rows, setRows] = useState<Row[]>(() =>
    source && source.items.length > 0
      ? source.items.map((it) => ({ key: ++rowKey, kind: it.kind, title: it.title, amount: centsToInput(it.amount), category_id: it.category_id, savings_goal_id: it.savings_goal_id, group_name: it.group_name, fill_rest: !!it.fill_rest }))
      : [{ key: ++rowKey, kind: 'expense', title: '', amount: '', category_id: null, savings_goal_id: null, group_name: '', fill_rest: false }],
  )
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const update = (key: number, patch: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)))
  const add = (kind: Kind, fill_rest = false) =>
    setRows((rs) => [
      ...rs,
      { key: ++rowKey, kind, title: '', amount: '', category_id: null, savings_goal_id: kind === 'savings' ? (activeGoals(goals)[0]?.id ?? null) : null, group_name: rs[rs.length - 1]?.group_name ?? '', fill_rest },
    ])
  const hasRest = rows.some((r) => r.fill_rest)
  const total = rows.reduce((s, r) => s + (r.fill_rest ? 0 : (parseMoney(r.amount) ?? 0)), 0)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return setError('Назовите шаблон, например «Ежемесячные платежи»')
    const items: TemplateInput['items'] = []
    for (const [i, r] of rows.entries()) {
      const cents = r.fill_rest || !r.amount.trim() ? 0 : parseMoney(r.amount)
      if (cents === null) return setError(`Строка ${i + 1}: сумма должна быть числом`)
      if (r.kind === 'expense' && !r.title.trim()) return setError(`Строка ${i + 1}: укажите название`)
      if (r.kind === 'savings' && !r.savings_goal_id) return setError(`Строка ${i + 1}: выберите цель накоплений`)
      items.push({ kind: r.kind, title: r.title.trim(), amount: cents, category_id: r.kind === 'expense' ? r.category_id : null, savings_goal_id: r.kind === 'savings' ? r.savings_goal_id : null, group_name: r.group_name.trim(), fill_rest: r.fill_rest })
    }
    if (items.length === 0) return setError('Добавьте хотя бы один пункт')
    setBusy(true)
    const body = { name: name.trim(), items }
    const ok = await mutate(() => (template ? api.updateTemplate(template.id, body) : api.createTemplate(body)), template ? 'Шаблон сохранён' : 'Шаблон создан')
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      wide
      onClose={onClose}
      title={template ? 'Редактировать шаблон' : 'Новый шаблон'}
      icon="copy"
      footer={
        <>
          <span className="mr-auto text-sm text-muted">
            Итого <span className="money text-ink">{money(total)}</span>
          </span>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="gold" icon="check" type="submit" form="template-form" disabled={busy}>
            Сохранить шаблон
          </Button>
        </>
      }
    >
      <form id="template-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <Field label="Название шаблона">
          {(id) => <input id={id} className="pixel-input" value={name} onChange={(e) => setName(e.target.value)} placeholder="Обычная зарплата" maxLength={60} required />}
        </Field>
        <div className="flex flex-col gap-2">
          <span className="label">Пункты</span>
          {rows.map((r, i) => (
            <div key={r.key} className="panel-inset grid grid-cols-[1fr_auto] gap-2 p-2 sm:grid-cols-[7rem_1fr_10rem_8rem_7rem_auto] sm:items-center">
              <select
                className="pixel-input col-span-2 sm:col-span-1"
                value={r.kind}
                onChange={(e) => {
                  const kind = e.target.value as Kind
                  update(r.key, { kind, savings_goal_id: kind === 'savings' ? (r.savings_goal_id ?? activeGoals(goals)[0]?.id ?? null) : null })
                }}
                aria-label={`Строка ${i + 1}: тип`}
              >
                <option value="expense">Расход</option>
                <option value="savings">В накопления</option>
              </select>
              <input
                className="pixel-input"
                value={r.title}
                onChange={(e) => update(r.key, { title: e.target.value })}
                placeholder={r.kind === 'savings' ? 'Название (необязательно)' : 'Ипотека'}
                aria-label={`Строка ${i + 1}: название`}
                maxLength={100}
              />
              <IconButton icon="trash" label={`Удалить строку ${i + 1}`} className="sm:order-last" onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))} disabled={rows.length === 1} />
              {r.kind === 'expense' ? (
                <select className="pixel-input" value={r.category_id ?? ''} onChange={(e) => update(r.key, { category_id: e.target.value ? Number(e.target.value) : null })} aria-label={`Строка ${i + 1}: категория`}>
                  <option value="">Без категории</option>
                  {categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              ) : (
                <select className="pixel-input" value={r.savings_goal_id ?? ''} onChange={(e) => update(r.key, { savings_goal_id: Number(e.target.value) })} aria-label={`Строка ${i + 1}: цель накоплений`}>
                  {goals.length === 0 && <option value="">Сначала создайте цель</option>}
                  {activeGoals(goals, r.savings_goal_id).map((g) => (
                    <option key={g.id} value={g.id}>
                      {goalOptionLabel(g)}
                    </option>
                  ))}
                </select>
              )}
              <input className="pixel-input" list="template-groups" value={r.group_name} onChange={(e) => update(r.key, { group_name: e.target.value })} placeholder="Группа" aria-label={`Строка ${i + 1}: группа`} maxLength={60} />
              {r.fill_rest ? (
                <button
                  type="button"
                  className="pixel-input cursor-pointer !border-remain text-center font-pixel text-xs text-remain"
                  title="Строка заберёт всё, что останется от зарплаты после остальных строк. Нажмите, чтобы ввести сумму вручную."
                  onClick={() => update(r.key, { fill_rest: false })}
                >
                  весь остаток
                </button>
              ) : (
                <input className="pixel-input money text-right" inputMode="decimal" value={r.amount} onChange={(e) => update(r.key, { amount: e.target.value })} placeholder="0" aria-label={`Строка ${i + 1}: сумма`} />
              )}
            </div>
          ))}
          <div className="flex flex-wrap gap-2 pt-1">
            <Button size="sm" icon="plus" onClick={() => add('expense')}>
              Расход
            </Button>
            <Button size="sm" variant="purple" icon="plus" onClick={() => add('savings')} disabled={goals.length === 0}>
              В накопления
            </Button>
            <Button size="sm" variant="green" icon="plus" onClick={() => add('savings', true)} disabled={goals.length === 0 || hasRest}>
              Весь остаток в цель
            </Button>
          </div>
          <p className="text-xs text-faint">
            Суммы можно оставить нулевыми и указать при применении шаблона. Строка «весь остаток» сама посчитает, сколько осталось от зарплаты после остальных строк.
          </p>
          <datalist id="template-groups">
            {[...new Set(rows.map((r) => r.group_name.trim()).filter(Boolean))].map((g) => (
              <option key={g} value={g} aria-label={g} />
            ))}
          </datalist>
        </div>
      </form>
    </Modal>
  )
}

export function CategoryModal({ category, onClose }: { category?: Category; onClose: () => void }) {
  const { mutate } = useData()
  const [name, setName] = useState(category?.name ?? '')
  const [icon, setIcon] = useState(category?.icon ?? 'coins')
  const [color, setColor] = useState(category?.color ?? '#38bdf8')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return setError('Укажите название категории')
    setBusy(true)
    const body = { name: name.trim(), icon, color }
    const ok = await mutate(() => (category ? api.updateCategory(category.id, body) : api.createCategory(body)), category ? 'Категория сохранена' : 'Категория добавлена')
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={category ? 'Редактировать категорию' : 'Новая категория'}
      icon="list-box"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="gold" icon="check" type="submit" form="category-form" disabled={busy}>
            Сохранить
          </Button>
        </>
      }
    >
      <form id="category-form" onSubmit={submit} className="flex flex-col gap-4">
        <FormError message={error} />
        <Field label="Название">
          {(id) => <input id={id} className="pixel-input" value={name} onChange={(e) => setName(e.target.value)} placeholder="Продукты" maxLength={60} required />}
        </Field>
        <Field label="Иконка">{() => <IconPicker value={icon} color={color} onChange={setIcon} />}</Field>
        <Field label="Цвет">{() => <ColorPicker value={color} onChange={setColor} />}</Field>
      </form>
    </Modal>
  )
}
