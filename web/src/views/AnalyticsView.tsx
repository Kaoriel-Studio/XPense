import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Cell, Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api } from '../api'
import type { Analytics } from '../types'
import { errorMessage, useData } from '../lib/store'
import { navigate } from '../lib/router'
import { formatDate, formatDateShort, fromISO, money, moneyShort, monthLabel, pct, toISO } from '../lib/format'
import { COLORS, Empty, FormError, PageHeader, Panel, Spinner, StatTile, Toggle } from '../components/ui'
import { Icon } from '../components/Icon'

type Mode = 'range' | 'income'
type Period = 'month' | 'quarter' | 'year'

const AXIS = { stroke: '#6c6a8f', tickLine: false, axisLine: { stroke: '#37375a', strokeWidth: 2 } }
const GRID = <CartesianGrid stroke="#2c2c47" strokeDasharray="4 4" vertical={false} />

function periodRange(period: Period, offset: number) {
  const now = new Date()
  let start: Date
  let end: Date
  let label: string
  if (period === 'month') {
    start = new Date(now.getFullYear(), now.getMonth() + offset, 1)
    end = new Date(start.getFullYear(), start.getMonth() + 1, 0)
    label = monthLabel(toISO(start))
  } else if (period === 'quarter') {
    const q = Math.floor(now.getMonth() / 3) + offset
    start = new Date(now.getFullYear(), q * 3, 1)
    end = new Date(start.getFullYear(), start.getMonth() + 3, 0)
    label = `${Math.floor(start.getMonth() / 3) + 1}-й кв. ${start.getFullYear()}`
  } else {
    start = new Date(now.getFullYear() + offset, 0, 1)
    end = new Date(start.getFullYear(), 11, 31)
    label = String(start.getFullYear())
  }
  return { from: toISO(start), to: toISO(end), label }
}

function TipBox({ title, rows }: { title?: string; rows: { label: string; value: string; color?: string }[] }) {
  return (
    <div className="panel !m-0 min-w-40 !bg-panel-2 px-3 py-2 text-xs">
      {title && <div className="mb-1 font-pixel text-sm text-ink">{title}</div>}
      {rows.map((r) => (
        <div key={r.label} className="flex items-center justify-between gap-4">
          <span className="flex items-center gap-1.5 text-muted">
            {r.color && <span className="inline-block h-2.5 w-2.5" style={{ background: r.color }} />}
            {r.label}
          </span>
          <span className="money text-ink">{r.value}</span>
        </div>
      ))}
    </div>
  )
}

function ChartPanel({ title, icon, children, className = '' }: { title: string; icon: string; children: ReactNode; className?: string }) {
  return (
    <Panel title={title} icon={<Icon name={icon} className="text-gold" />} className={className}>
      {children}
    </Panel>
  )
}

export function AnalyticsView({ params }: { params: URLSearchParams }) {
  const { incomes, version } = useData()
  const paramIncome = Number(params.get('income') ?? 0)
  const [mode, setMode] = useState<Mode>(paramIncome ? 'income' : 'range')
  const [period, setPeriod] = useState<Period>('month')
  const [offset, setOffset] = useState(0)
  const [incomeId, setIncomeId] = useState<number>(paramIncome)
  const [fetched, setFetched] = useState<Analytics | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [table, setTable] = useState(false)
  const [seenParam, setSeenParam] = useState(paramIncome)
  if (paramIncome !== seenParam) {
    setSeenParam(paramIncome)
    if (paramIncome) {
      setMode('income')
      setIncomeId(paramIncome)
    }
  }
  const activeIncome = incomeId || incomes[0]?.id || 0

  const range = useMemo(() => periodRange(period, offset), [period, offset])

  useEffect(() => {
    if (mode === 'income' && !activeIncome) return
    let live = true
    const req = mode === 'income' ? api.analytics({ income_id: activeIncome }) : api.analytics({ from: range.from, to: range.to })
    req
      .then((d) => {
        if (!live) return
        setFetched(d)
        setError(null)
      })
      .catch((e) => live && setError(errorMessage(e)))
    return () => {
      live = false
    }
  }, [mode, activeIncome, range.from, range.to, version])

  const data = mode === 'income' && !activeIncome ? null : fetched
  const b = data?.breakdown
  const available = b ? b.received + b.topup : 0
  const breakdown = b
    ? [
        { name: 'Потрачено', value: b.spent, color: COLORS.spent },
        { name: 'В конвертах', value: b.planned, color: COLORS.planned },
        { name: 'Резерв на траты', value: b.reserved, color: COLORS.reserve },
        { name: 'Накоплено', value: b.saved, color: COLORS.saved },
        { name: 'Не распределено', value: Math.max(b.remaining, 0), color: COLORS.remain },
      ]
    : []
  const totalExpenses = data?.by_category.reduce((s, c) => s + c.amount, 0) ?? 0
  const growth = (data?.savings_growth ?? []).map((p) => ({ ...p, t: fromISO(p.date).getTime() }))
  const comparison = (data?.comparison ?? []).map((c) => ({ ...c, expenses: c.spent + c.planned, label: formatDateShort(c.date) }))
  const highlight = data?.mode === 'income' ? data.income?.id : undefined

  return (
    <>
      <PageHeader title="Аналитика" subtitle="Куда уходят деньги — зарплата за зарплатой" icon="script" />

      <div className="panel mb-4 flex flex-wrap items-center gap-3 p-3">
        <Toggle
          value={mode}
          onChange={setMode}
          options={[
            { value: 'range', label: 'Период', icon: 'calendar' },
            { value: 'income', label: 'Один доход', icon: 'coins' },
          ]}
        />
        {mode === 'range' ? (
          <>
            <Toggle
              value={period}
              onChange={(p) => {
                setPeriod(p)
                setOffset(0)
              }}
              options={[
                { value: 'month', label: 'Месяц' },
                { value: 'quarter', label: 'Квартал' },
                { value: 'year', label: 'Год' },
              ]}
            />
            <div className="flex items-center gap-1">
              <button type="button" className="pixel-btn h-9 w-9" onClick={() => setOffset((o) => o - 1)} aria-label="Предыдущий период">
                <Icon name="chevron-left" size={18} />
              </button>
              <span className="min-w-32 text-center font-pixel text-base text-gold">{range.label}</span>
              <button type="button" className="pixel-btn h-9 w-9" onClick={() => setOffset((o) => o + 1)} aria-label="Следующий период" disabled={offset >= 0}>
                <Icon name="chevron-right" size={18} />
              </button>
            </div>
          </>
        ) : (
          <select
            className="pixel-input !w-auto min-w-56"
            value={activeIncome || ''}
            onChange={(e) => {
              setIncomeId(Number(e.target.value))
              if (paramIncome) navigate('analytics')
            }}
            aria-label="Доход"
            disabled={incomes.length === 0}
          >
            {incomes.length === 0 && <option value="">Доходов пока нет</option>}
            {incomes.map((i) => (
              <option key={i.id} value={i.id}>
                {i.title} — {formatDate(i.date)} ({money(i.amount)})
              </option>
            ))}
          </select>
        )}
        <label className="ml-auto flex cursor-pointer items-center gap-2 font-pixel text-sm text-muted">
          <input type="checkbox" className="h-4 w-4 accent-[var(--color-gold)]" checked={table} onChange={(e) => setTable(e.target.checked)} />
          Показать таблицами
        </label>
      </div>

      <FormError message={error} />
      {!data ? (
        mode === 'income' && incomes.length === 0 ? (
          <div className="panel">
            <Empty icon="script" title="Добавьте доход, чтобы увидеть аналитику" />
          </div>
        ) : (
          <Spinner />
        )
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          <ChartPanel title={data.mode === 'income' ? `Структура — ${data.income?.title}` : 'Структура доходов'} icon="chart" className="lg:col-span-2">
            <div className="grid items-center gap-4 md:grid-cols-[16rem_1fr]">
              {b && b.received > 0 ? (
                <div className="relative mx-auto h-56 w-56">
                  <ResponsiveContainer>
                    <PieChart>
                      <Pie data={breakdown} dataKey="value" nameKey="name" innerRadius="62%" outerRadius="100%" stroke="#232338" strokeWidth={2} startAngle={90} endAngle={-270} isAnimationActive={false}>
                        {breakdown.map((s) => (
                          <Cell key={s.name} fill={s.color} />
                        ))}
                      </Pie>
                      <Tooltip
                        content={({ active, payload }) =>
                          active && payload?.[0] ? (
                            <TipBox rows={[{ label: String(payload[0].name), value: `${money(Number(payload[0].value))} · ${pct(Number(payload[0].value), available).toFixed(1)}%`, color: (payload[0].payload as { color: string }).color }]} />
                          ) : null
                        }
                      />
                    </PieChart>
                  </ResponsiveContainer>
                  <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
                    <span className="label !text-[11px]">Получено</span>
                    <span className="money text-xl font-bold text-gold">{moneyShort(b.received)}</span>
                  </div>
                </div>
              ) : (
                <Empty icon="chart" title="Нет доходов за период" />
              )}
              <div className="flex flex-col gap-3">
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                  <StatTile label="Получено" value={b?.received ?? 0} tone="gold" icon="coins" />
                  <StatTile label="Потрачено" value={b?.spent ?? 0} tone="spent" icon="receipt" hint={pctOf(b?.spent, available)} />
                  <StatTile label="В конвертах" value={b?.planned ?? 0} tone="planned" icon="wallet" hint={pctOf(b?.planned, available)} />
                  <StatTile label="Резерв на траты" value={b?.reserved ?? 0} tone="reserve" icon="hourglass" hint={pctOf(b?.reserved, available)} />
                  <StatTile label="Накоплено" value={b?.saved ?? 0} tone="saved" icon="archive" hint={pctOf(b?.saved, available)} />
                  <StatTile label="Не распределено" value={b?.remaining ?? 0} tone="remain" icon="coins" hint={pctOf(b?.remaining, available)} />
                </div>
                {b && b.topup > 0 && (
                  <p className="text-xs text-muted">
                    Из целей: <span className="money text-saved">{money(b.topup)}</span> — эти деньги потрачены или распределены сверх полученного дохода.
                  </p>
                )}
                {data.mode === 'range' && (data.deposits > 0 || data.withdrawals > 0) && (
                  <p className="text-xs text-muted">
                    Накопления за период: <span className="text-remain">+{money(data.deposits)}</span> пополнено,{' '}
                    <span className="text-spent">−{money(data.withdrawals)}</span> снято (включая отдельные пополнения).
                  </p>
                )}
              </div>
            </div>
          </ChartPanel>

          <ChartPanel title="Расходы по категориям" icon="list-box">
            {data.by_category.length === 0 ? (
              <Empty icon="receipt" title="Нет расходов" />
            ) : table ? (
              <DataTable head={['Категория', 'Сумма', '%']} rows={data.by_category.map((c) => [c.name, money(c.amount), pctOf(c.amount, totalExpenses)])} />
            ) : (
              <div style={{ height: Math.max(160, data.by_category.length * 36 + 30) }}>
                <ResponsiveContainer>
                  <BarChart data={data.by_category} layout="vertical" margin={{ left: 8, right: 16, top: 4, bottom: 4 }} barCategoryGap={6}>
                    <XAxis type="number" {...AXIS} tickFormatter={moneyShort} />
                    <YAxis type="category" dataKey="name" {...AXIS} width={96} tick={{ fill: '#ecebf5', fontSize: 12 }} />
                    <Tooltip
                      cursor={{ fill: 'rgb(255 255 255 / 0.04)' }}
                      content={({ active, payload }) =>
                        active && payload?.[0] ? (
                          <TipBox
                            title={String((payload[0].payload as { name: string }).name)}
                            rows={[{ label: 'Потрачено', value: `${money(Number(payload[0].value))} · ${pctOf(Number(payload[0].value), totalExpenses)}` }]}
                          />
                        ) : null
                      }
                    />
                    <Bar dataKey="amount" radius={[0, 4, 4, 0]} isAnimationActive={false}>
                      {data.by_category.map((c) => (
                        <Cell key={c.name} fill={c.color} />
                      ))}
                    </Bar>
                  </BarChart>
                </ResponsiveContainer>
              </div>
            )}
          </ChartPanel>

          <ChartPanel title="Рост накоплений" icon="trending-up">
            {growth.every((g) => g.balance === 0) ? (
              <Empty icon="archive" title="Пока нет операций с накоплениями" />
            ) : table ? (
              <DataTable head={['Дата', 'Всего накоплено']} rows={growth.map((g) => [formatDate(g.date), money(g.balance)])} />
            ) : (
              <div className="h-64">
                <ResponsiveContainer>
                  <AreaChart data={growth} margin={{ left: 8, right: 16, top: 8, bottom: 4 }}>
                    <defs>
                      <linearGradient id="savingsFill" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor={COLORS.saved} stopOpacity={0.45} />
                        <stop offset="100%" stopColor={COLORS.saved} stopOpacity={0.03} />
                      </linearGradient>
                    </defs>
                    {GRID}
                    <XAxis dataKey="t" type="number" scale="time" domain={['dataMin', 'dataMax']} {...AXIS} tickFormatter={(t: number) => formatDateShort(toISO(new Date(t)))} minTickGap={24} />
                    <YAxis {...AXIS} tickFormatter={moneyShort} width={64} />
                    <Tooltip
                      cursor={{ stroke: '#9d9bbd', strokeDasharray: '3 3' }}
                      content={({ active, payload }) =>
                        active && payload?.[0] ? (
                          <TipBox title={formatDate((payload[0].payload as { date: string }).date)} rows={[{ label: 'Всего накоплено', value: money(Number(payload[0].value)), color: COLORS.saved }]} />
                        ) : null
                      }
                    />
                    <Area type="stepAfter" dataKey="balance" stroke={COLORS.saved} strokeWidth={2} fill="url(#savingsFill)" isAnimationActive={false} dot={growth.length < 30 ? { r: 3, fill: COLORS.saved, stroke: '#232338', strokeWidth: 2 } : false} activeDot={{ r: 5, stroke: '#232338', strokeWidth: 2 }} />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            )}
            {data.mode === 'income' && <p className="mt-2 text-[11px] text-faint">Общий баланс по всем целям за всё время.</p>}
          </ChartPanel>

          <ChartPanel title="Сравнение зарплат" icon="chart-bar-big" className="lg:col-span-2">
            {comparison.length === 0 ? (
              <Empty icon="coins" title="Нет доходов для сравнения" />
            ) : table ? (
              <DataTable
                head={['Доход', 'Дата', 'Получено', 'Расходы', 'Накоплено', 'Доля накоплений']}
                rows={comparison.map((c) => [c.title, formatDate(c.date), money(c.amount), money(c.expenses), money(c.saved), `${c.savings_rate.toFixed(1)}%`])}
              />
            ) : (
              <>
                <div className="mb-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted">
                  {[
                    ['Получено', COLORS.gold],
                    ['Расходы (вкл. конверты)', COLORS.spent],
                    ['Накоплено', COLORS.saved],
                  ].map(([l, c]) => (
                    <span key={l} className="flex items-center gap-1.5">
                      <span className="inline-block h-2.5 w-2.5" style={{ background: c }} />
                      {l}
                    </span>
                  ))}
                  {data.mode === 'income' && <span className="text-faint">· Выделены выбранный доход и предыдущие</span>}
                </div>
                <div className="h-64">
                  <ResponsiveContainer>
                    <BarChart data={comparison} margin={{ left: 8, right: 16, top: 8, bottom: 4 }} barGap={2} barCategoryGap="22%">
                      {GRID}
                      <XAxis dataKey="label" {...AXIS} minTickGap={8} />
                      <YAxis {...AXIS} tickFormatter={moneyShort} width={64} />
                      <Tooltip cursor={{ fill: 'rgb(255 255 255 / 0.04)' }} content={({ active, payload }) => (active && payload?.[0] ? <ComparisonTip c={payload[0].payload as (typeof comparison)[number]} /> : null)} />
                      {(['amount', 'expenses', 'saved'] as const).map((key) => (
                        <Bar key={key} dataKey={key} name={key} radius={[4, 4, 0, 0]} isAnimationActive={false}>
                          {comparison.map((c) => (
                            <Cell key={c.income_id} fill={key === 'amount' ? COLORS.gold : key === 'expenses' ? COLORS.spent : COLORS.saved} fillOpacity={highlight && c.income_id !== highlight ? 0.45 : 1} />
                          ))}
                        </Bar>
                      ))}
                    </BarChart>
                  </ResponsiveContainer>
                </div>
                <h3 className="mt-5 mb-2 flex items-center gap-2 text-base font-semibold">
                  <Icon name="archive" size={18} className="text-saved" /> Доля накоплений по доходам
                </h3>
                <div className="h-36">
                  <ResponsiveContainer>
                    <BarChart data={comparison} margin={{ left: 8, right: 16, top: 16, bottom: 4 }}>
                      {GRID}
                      <XAxis dataKey="label" {...AXIS} minTickGap={8} />
                      <YAxis {...AXIS} tickFormatter={(v: number) => `${v}%`} width={64} domain={[0, (max: number) => Math.max(10, Math.ceil(max / 10) * 10)]} />
                      <Tooltip cursor={{ fill: 'rgb(255 255 255 / 0.04)' }} content={({ active, payload }) => (active && payload?.[0] ? <ComparisonTip c={payload[0].payload as (typeof comparison)[number]} /> : null)} />
                      <Bar dataKey="savings_rate" radius={[4, 4, 0, 0]} isAnimationActive={false} label={comparison.length <= 12 ? { position: 'top', fill: '#9d9bbd', fontSize: 11, formatter: (v: unknown) => `${Number(v).toFixed(0)}%` } : false}>
                        {comparison.map((c) => (
                          <Cell key={c.income_id} fill={COLORS.saved} fillOpacity={highlight && c.income_id !== highlight ? 0.45 : 1} />
                        ))}
                      </Bar>
                    </BarChart>
                  </ResponsiveContainer>
                </div>
              </>
            )}
          </ChartPanel>
        </div>
      )}
    </>
  )
}

function ComparisonTip({ c }: { c: { title: string; date: string; amount: number; spent: number; planned: number; saved: number; reserved: number; remaining: number; savings_rate: number } }) {
  return (
    <TipBox
      title={`${c.title} · ${formatDateShort(c.date)}`}
      rows={[
        { label: 'Получено', value: money(c.amount), color: COLORS.gold },
        { label: 'Потрачено', value: money(c.spent), color: COLORS.spent },
        { label: 'В конвертах', value: money(c.planned), color: COLORS.planned },
        { label: 'Резерв на траты', value: money(c.reserved), color: COLORS.reserve },
        { label: 'Накоплено', value: money(c.saved), color: COLORS.saved },
        { label: 'Не распределено', value: money(c.remaining), color: COLORS.remain },
        { label: 'Доля накоплений', value: `${c.savings_rate.toFixed(1)}%` },
      ]}
    />
  )
}

function DataTable({ head, rows }: { head: string[]; rows: string[][] }) {
  return (
    <div className="max-h-80 overflow-auto">
      <table className="w-full text-left text-sm">
        <thead className="sticky top-0 bg-panel">
          <tr>
            {head.map((h, i) => (
              <th key={h} className={`label border-b-2 border-edge px-2 py-2 !text-[11px] ${i > 0 ? 'text-right' : ''}`}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i} className="border-b border-edge/60">
              {r.map((cell, j) => (
                <td key={j} className={`px-2 py-1.5 ${j > 0 ? 'text-right tabular-nums' : ''}`}>
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const pctOf = (part?: number, whole?: number) => (whole ? `${pct(part ?? 0, whole).toFixed(1)}%` : '—')
