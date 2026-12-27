import { useState } from 'react'
import { useData } from '../lib/store'
import { href } from '../lib/router'
import { money, pct, plural, todayISO, monthLabel } from '../lib/format'
import { Button, Empty, Legend, PageHeader, Panel, SegmentBar, StatTile } from '../components/ui'
import { Chest, Icon } from '../components/Icon'
import { IncomeCard, incomeSegments } from '../components/IncomeCard'
import { IncomeModal } from '../components/IncomeForms'
import { Gems, ProgressRow } from './HeroView'
import { Hero, equippedTitle } from '../lib/game'

export function Dashboard() {
  const { incomes, goals, summary, game } = useData()
  const [adding, setAdding] = useState(false)
  const month = summary?.this_month
  const all = summary?.all_time
  const recent = incomes.slice(0, 4)
  const unallocated = incomes.filter((i) => i.remaining > 0)

  return (
    <>
      <PageHeader
        title="Главная"
        subtitle={`Обзор: ${monthLabel(todayISO())}`}
        icon="home"
        actions={
          <Button variant="gold" icon="plus" onClick={() => setAdding(true)}>
            Добавить доход
          </Button>
        }
      />

      <div className="grid gap-4 lg:grid-cols-3">
        <Panel title="Этот месяц" icon={<Icon name="calendar" className="text-gold" />} className="lg:col-span-2">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            <StatTile label="Получено" value={month?.received ?? 0} tone="gold" icon="coins" />
            <StatTile label="Потрачено" value={month?.spent ?? 0} tone="spent" icon="receipt" />
            <StatTile label="В конвертах" value={month?.planned ?? 0} tone="planned" icon="wallet" />
            <StatTile label="Резерв на траты" value={month?.reserved ?? 0} tone="reserve" icon="hourglass" />
            <StatTile label="Накоплено" value={month?.saved ?? 0} tone="saved" icon="archive" />
            <StatTile label="Не распределено" value={month?.remaining ?? 0} tone="remain" icon="coins" />
          </div>
          {month && month.received > 0 && (
            <div className="mt-4 flex flex-col gap-2">
              <SegmentBar segments={incomeSegments(month)} total={month.received + month.topup} blocks={32} height={16} />
              <Legend items={incomeSegments(month)} total={month.received + month.topup} />
              {month.topup > 0 && (
                <p className="text-xs text-muted">
                  Добавлено из целей: <span className="money text-saved">{money(month.topup)}</span>
                </p>
              )}
            </div>
          )}
          {all && (
            <p className="mt-4 text-xs text-muted">
              За всё время: получено <span className="money text-gold">{money(all.received)}</span> ({summary?.income_count ?? 0} {plural(summary?.income_count ?? 0, 'доход', 'дохода', 'доходов')})
              · не распределено <span className="money text-remain">{money(all.remaining)}</span> · доля накоплений{' '}
              <span className="money text-saved">{pct(all.saved, all.received).toFixed(1)}%</span>
            </p>
          )}
        </Panel>

        <Panel
          title="Накопления"
          icon={<Chest size={24} />}
          actions={
            <a href={href('savings')} className="font-pixel text-xs text-muted hover:text-ink">
              Все цели ▸
            </a>
          }
        >
          <div className="money text-3xl font-bold text-saved">{money(summary?.savings_balance ?? 0)}</div>
          {summary && summary.savings_target > 0 && (
            <p className="mt-1 text-xs text-muted">
              из {money(summary.savings_target)} по долгосрочным целям ({pct(summary.savings_balance, summary.savings_target).toFixed(0)}%)
            </p>
          )}
          {summary && summary.reserve_balance > 0 && (
            <p className="mt-1 flex items-center gap-1 text-xs text-muted">
              <Icon name="hourglass" size={14} className="text-reserve" />
              ещё <span className="money text-reserve">{money(summary.reserve_balance)}</span> в резерве на траты
            </p>
          )}
          <ul className="mt-4 flex flex-col gap-3">
            {goals.length === 0 && (
              <li className="text-sm text-faint">
                Целей пока нет.{' '}
                <a className="text-saved underline" href={href('savings', { new: 1 })}>
                  Создать
                </a>
              </li>
            )}
            {[...goals.filter((g) => !g.archived && g.kind === 'long'), ...goals.filter((g) => !g.archived && g.kind === 'short')].slice(0, 5).map((g) => (
              <li key={g.id} className="flex flex-col gap-1">
                <div className="flex flex-wrap items-baseline justify-between gap-x-2 text-sm">
                  <span className="flex max-w-full min-w-0 items-center gap-1.5">
                    <span className="shrink-0" style={{ color: g.color }}>
                      <Icon name={g.icon} size={16} />
                    </span>
                    <span className="truncate">{g.name}</span>
                    {g.kind === 'short' && <span className="shrink-0 text-[11px] text-reserve">на траты</span>}
                  </span>
                  <span className="money ml-auto text-xs whitespace-nowrap text-muted">
                    {money(g.balance)}
                    {g.target > 0 && ` / ${money(g.target)}`}
                  </span>
                </div>
                <SegmentBar
                  segments={[{ value: g.target > 0 ? Math.min(g.balance, g.target) : g.balance, color: g.color, label: g.name }]}
                  total={g.target > 0 ? g.target : Math.max(g.balance, 1)}
                  blocks={16}
                  height={8}
                />
              </li>
            ))}
          </ul>
        </Panel>
      </div>

      {unallocated.length > 0 && (
        <div className="panel mt-4 flex flex-wrap items-center gap-3 !bg-panel-2 p-3 text-sm">
          <Icon name="info-box" className="text-remain" />
          <span>
            <span className="money text-remain">{money(unallocated.reduce((s, i) => s + i.remaining, 0))}</span> ещё не распределено в {unallocated.length} {plural(unallocated.length, 'доходе', 'доходах', 'доходах')}. У каждой монеты должна быть задача!
          </span>
        </div>
      )}

      {game && (
        <Panel className="mt-4">
          <div className="flex flex-col gap-4 md:flex-row md:items-start">
            <a href={href('hero')} className="flex shrink-0 items-center gap-3 md:w-56 md:flex-col md:items-start">
              <div className="grid size-20 place-items-center bg-bg-deep">
                <Hero skin={game.equipped.skin} size={64} />
              </div>
              <div>
                <div className="font-pixel text-lg font-bold">Ур. {summary?.profile.level ?? 1}</div>
                <div className="text-xs text-gold">{equippedTitle(game)}</div>
                <Gems value={game.gems} className="mt-1 text-sm" />
                {game.gems >= game.chest_price && <div className="animate-blink mt-1 font-pixel text-[11px] text-gold">Можно открыть сундук ▸</div>}
              </div>
            </a>
            <div className="min-w-0 flex-1">
              <div className="mb-1 flex items-center justify-between">
                <h2 className="flex items-center gap-2 font-pixel text-base font-semibold">
                  <Icon name="script" className="text-gold" />
                  Задания месяца · {game.quests.filter((q) => q.done).length}/{game.quests.length}
                </h2>
                <a href={href('hero')} className="font-pixel text-xs text-muted hover:text-ink">
                  Все ▸
                </a>
              </div>
              <ul className="grid gap-x-6 divide-edge sm:grid-cols-2">
                {[...game.quests]
                  .toSorted((a, b) => Number(a.done) - Number(b.done))
                  .slice(0, 4)
                  .map((q) => (
                    <ProgressRow key={q.id} g={q} />
                  ))}
              </ul>
            </div>
          </div>
        </Panel>
      )}

      <section className="mt-6">
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-xl font-semibold">Последние доходы</h2>
          {incomes.length > recent.length && (
            <a href={href('income')} className="font-pixel text-sm text-muted hover:text-ink">
              Все доходы ▸
            </a>
          )}
        </div>
        {recent.length === 0 ? (
          <div className="panel">
            <Empty icon="coins" title="Доходов пока нет">
              <p className="max-w-sm text-sm text-faint">Добавьте первую зарплату и распределите её на расходы и накопления прямо в карточке.</p>
              <Button variant="gold" icon="plus" onClick={() => setAdding(true)}>
                Добавить доход
              </Button>
            </Empty>
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            {recent.map((i, idx) => (
              <IncomeCard key={i.id} income={i} defaultOpen={idx === 0} />
            ))}
          </div>
        )}
      </section>

      {adding && <IncomeModal onClose={() => setAdding(false)} />}
    </>
  )
}
