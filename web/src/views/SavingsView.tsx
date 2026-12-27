import { useEffect, useState, type ReactNode } from 'react'
import { api } from '../api'
import type { GoalKind, SavingsGoal, SavingsTransaction, TxKind } from '../types'
import { useData } from '../lib/store'
import { formatDate, money, pct } from '../lib/format'
import { daysUntil, dueLabel } from '../lib/goals'
import { Button, ConfirmModal, Empty, IconButton, PageHeader, Panel, SegmentBar } from '../components/ui'
import { Chest, Icon } from '../components/Icon'
import { GoalLogModal, GoalModal, TransactionModal, TransferModal, TxList, outLabel } from '../components/SavingsForms'

type Dialog =
  | { type: 'new'; kind: GoalKind }
  | { type: 'edit'; goal: SavingsGoal }
  | { type: 'delete'; goal: SavingsGoal }
  | { type: 'tx'; goal: SavingsGoal; kind: TxKind }
  | { type: 'log'; goal: SavingsGoal }
  | { type: 'transfer'; goal: SavingsGoal }

export function SavingsView({ params }: { params: URLSearchParams }) {
  const { goals, incomes, summary, version, mutate } = useData()
  const [dialog, setDialog] = useState<Dialog | null>(params.has('new') ? { type: 'new', kind: 'long' } : null)
  const [recent, setRecent] = useState<SavingsTransaction[]>([])
  const [showArchived, setShowArchived] = useState(false)
  const close = () => setDialog(null)

  useEffect(() => {
    api.recentTransactions(15).then(setRecent).catch(() => setRecent([]))
  }, [version])

  const long = goals.filter((g) => !g.archived && g.kind === 'long')
  const short = goals
    .filter((g) => !g.archived && g.kind === 'short')
    .toSorted((a, b) => (a.due_date || '9999').localeCompare(b.due_date || '9999'))
  const archived = goals.filter((g) => g.archived)

  const longTotal = long.reduce((s, g) => s + g.balance, 0)
  const longTargets = long.reduce((s, g) => s + g.target, 0)
  const shortTotal = short.reduce((s, g) => s + g.balance, 0)
  const shortNeed = short.reduce((s, g) => s + (isSpentOut(g) ? 0 : Math.max(g.target - g.balance - g.withdrawn, 0)), 0)

  const setArchived = (g: SavingsGoal, isArchived: boolean) =>
    mutate(
      () => api.updateGoal(g.id, { name: g.name, icon: g.icon, color: g.color, target: g.target, note: g.note, kind: g.kind, due_date: g.due_date, archived: isArchived }),
      isArchived ? `«${g.name}» перенесена в завершённые` : `«${g.name}» снова активна`,
    )

  const card = (g: SavingsGoal) => (
    <GoalCard
      key={g.id}
      goal={g}
      onLog={() => setDialog({ type: 'log', goal: g })}
      onEdit={() => setDialog({ type: 'edit', goal: g })}
      onDelete={() => setDialog({ type: 'delete', goal: g })}
      onTx={(kind) => setDialog({ type: 'tx', goal: g, kind })}
      onTransfer={incomes.length > 0 || goals.some((o) => !o.archived && o.id !== g.id) ? () => setDialog({ type: 'transfer', goal: g }) : undefined}
      onArchive={(a) => setArchived(g, a)}
    />
  )

  return (
    <>
      <PageHeader
        title="Накопления"
        subtitle="Долгосрочные накопления — отдельно от денег, отложенных на скорые траты"
        icon="archive"
        actions={
          <Button variant="purple" icon="plus" onClick={() => setDialog({ type: 'new', kind: 'long' })}>
            Новая цель
          </Button>
        }
      />

      <div className="mb-6 grid gap-4 md:grid-cols-2">
        <Panel>
          <div className="flex items-center gap-4">
            <Chest open={longTotal > 0} size={52} />
            <div className="min-w-0">
              <div className="label">Накоплено</div>
              <div className="money text-3xl font-bold text-saved sm:text-4xl">{money(longTotal)}</div>
              <div className="text-xs text-muted">
                {longTargets > 0 ? `${pct(longTotal, longTargets).toFixed(1)}% от ${money(longTargets)}` : 'долгосрочные цели'}
                {summary && <span className="text-gold"> · {summary.profile.xp} XP</span>}
              </div>
            </div>
          </div>
        </Panel>
        <Panel>
          <div className="flex items-center gap-4">
            <span className="grid size-[52px] shrink-0 place-items-center bg-bg-deep text-reserve">
              <Icon name="hourglass" size={32} />
            </span>
            <div className="min-w-0">
              <div className="label">Резерв на траты</div>
              <div className="money text-3xl font-bold text-reserve sm:text-4xl">{money(shortTotal)}</div>
              <div className="text-xs text-muted">{shortNeed > 0 ? `ещё нужно отложить ${money(shortNeed)}` : 'скоро станет расходами — это не накопления'}</div>
            </div>
          </div>
        </Panel>
      </div>

      {goals.length === 0 ? (
        <div className="panel">
          <Empty icon="archive" title="Целей пока нет">
            <p className="max-w-sm text-sm text-faint">Создайте долгосрочную цель — «Подушка безопасности» — и резервы на скорые траты — «Новогодние подарки».</p>
            <Button variant="purple" icon="plus" onClick={() => setDialog({ type: 'new', kind: 'long' })}>
              Создать цель
            </Button>
          </Empty>
        </div>
      ) : (
        <>
          <Section title="Долгосрочные накопления" hint="Важные деньги, которые копятся. Дают XP." icon="archive" tone="text-saved" onAdd={() => setDialog({ type: 'new', kind: 'long' })} empty="Нет долгосрочных целей">
            {long.map(card)}
          </Section>
          <Section
            title="Резерв на скорые траты"
            hint="Подарки, подписки, поездки — отложено, чтобы потратить. Потратили всё — «Завершить»."
            icon="hourglass"
            tone="text-reserve"
            onAdd={() => setDialog({ type: 'new', kind: 'short' })}
            empty="Нет резервов"
          >
            {short.map(card)}
          </Section>
          {archived.length > 0 && (
            <section className="mt-6">
              <button type="button" className="flex cursor-pointer items-center gap-2 font-pixel text-sm text-muted hover:text-ink" onClick={() => setShowArchived((v) => !v)}>
                <Icon name={showArchived ? 'chevron-down' : 'chevron-right'} size={16} />
                Завершённые ({archived.length})
              </button>
              {showArchived && <div className="mt-3 grid gap-4 opacity-80 sm:grid-cols-2 xl:grid-cols-3">{archived.map(card)}</div>}
            </section>
          )}
        </>
      )}

      {recent.length > 0 && (
        <Panel title="Последние операции" icon={<Icon name="script" className="text-gold" />} className="mt-6">
          <p className="-mt-1 mb-2 text-xs text-faint">Ручные пополнения и снятия можно изменить или удалить. Переводы из зарплаты (значок монет) меняются в карточке дохода.</p>
          <TxList txs={recent} goals={goals} showGoal />
        </Panel>
      )}

      {dialog?.type === 'new' && <GoalModal defaultKind={dialog.kind} onClose={close} />}
      {dialog?.type === 'edit' && <GoalModal goal={dialog.goal} onClose={close} />}
      {dialog?.type === 'tx' && <TransactionModal goal={dialog.goal} defaultKind={dialog.kind} onClose={close} />}
      {dialog?.type === 'transfer' && <TransferModal goal={dialog.goal} onClose={close} />}
      {dialog?.type === 'log' && <GoalLogModal goal={goals.find((g) => g.id === dialog.goal.id) ?? dialog.goal} onClose={close} />}
      <ConfirmModal
        open={dialog?.type === 'delete'}
        title="Удалить цель?"
        message={
          dialog?.type === 'delete' && (
            <>
              Удалить «<b className="text-ink">{dialog.goal.name}</b>» вместе со всей историей операций? Если цель просто выполнена — лучше «Завершить», история сохранится.
            </>
          )
        }
        onClose={close}
        onConfirm={async () => {
          if (dialog?.type !== 'delete') return
          const id = dialog.goal.id
          close()
          await mutate(() => api.deleteGoal(id), 'Цель удалена')
        }}
      />
    </>
  )
}

function Section({ title, hint, icon, tone, onAdd, empty, children }: { title: string; hint: string; icon: string; tone: string; onAdd: () => void; empty: string; children: ReactNode[] }) {
  return (
    <section className="mt-6 first:mt-0">
      <div className="mb-3 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-2 font-pixel text-lg font-semibold">
            <Icon name={icon} className={tone} />
            {title}
          </h2>
          <p className="text-xs text-faint">{hint}</p>
        </div>
        <Button size="sm" variant="ghost" icon="plus" onClick={onAdd}>
          Добавить
        </Button>
      </div>
      {children.length === 0 ? <p className="panel-inset p-4 text-sm text-faint">{empty}</p> : <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">{children}</div>}
    </section>
  )
}

const isSpentOut = (g: SavingsGoal) => g.kind === 'short' && g.balance === 0 && g.deposited > 0

function GoalCard({
  goal: g,
  onLog,
  onEdit,
  onDelete,
  onTx,
  onTransfer,
  onArchive,
}: {
  goal: SavingsGoal
  onLog: () => void
  onEdit: () => void
  onDelete: () => void
  onTx: (kind: TxKind) => void
  onTransfer?: () => void
  onArchive: (archived: boolean) => void
}) {
  const short = g.kind === 'short'
  const hasTarget = g.target > 0
  const collected = short ? g.deposited : g.balance
  const progress = hasTarget ? pct(collected, g.target) : 0
  const done = hasTarget && collected >= g.target
  const overdue = short && g.due_date !== '' && daysUntil(g.due_date) < 0
  const spentOut = isSpentOut(g)

  return (
    <article className="panel flex flex-col gap-3 p-4">
      <header className="flex items-start gap-3">
        <div className="relative shrink-0">
          {short ? (
            <span className="grid size-11 place-items-center bg-bg-deep" style={{ color: g.color }}>
              <Icon name={g.icon} size={26} />
            </span>
          ) : (
            <>
              <Chest open={done} size={44} />
              <span className="absolute -right-1 -bottom-1 bg-panel p-0.5" style={{ color: g.color }}>
                <Icon name={g.icon} size={16} />
              </span>
            </>
          )}
        </div>
        <div className="min-w-0 flex-1">
          <h3 className="line-clamp-2 leading-tight font-semibold break-words" title={g.name}>
            {g.name}
          </h3>
          <p className="mt-0.5 text-xs text-muted">{hasTarget ? `${short ? 'Нужно' : 'Цель'}: ${money(g.target)}` : short ? 'Резерв' : 'Без целевой суммы'}</p>
          {short && g.due_date && (
            <p className={`text-xs ${overdue ? 'text-spent' : 'text-reserve'}`}>
              до {formatDate(g.due_date)} · {dueLabel(g.due_date)}
            </p>
          )}
        </div>
        <div className="-mr-2 -mt-1 flex shrink-0">
          <IconButton icon="script" label="Операции" onClick={onLog} />
          <IconButton icon="pencil" label="Редактировать цель" onClick={onEdit} />
          <IconButton icon="trash" label="Удалить цель" onClick={onDelete} />
        </div>
      </header>
      <div>
        <div className="mb-1.5 flex items-baseline justify-between">
          <span className="money text-2xl font-bold" style={{ color: g.color }}>
            {money(g.balance)}
          </span>
          {hasTarget && <span className={`font-pixel text-sm ${done ? 'text-gold' : 'text-muted'}`}>{done ? 'СОБРАНО!' : `${progress.toFixed(0)}%`}</span>}
        </div>
        <SegmentBar
          segments={
            short
              ? [
                  { value: g.withdrawn, color: '#6c6a8f', label: 'Потрачено' },
                  { value: g.balance, color: g.color, label: 'Осталось' },
                ]
              : [{ value: hasTarget ? Math.min(g.balance, g.target) : g.balance, color: g.color, label: 'Накоплено' }]
          }
          total={hasTarget ? Math.max(g.target, collected) : Math.max(collected, 1)}
          blocks={20}
        />
        <p className="mt-1 text-[11px] text-faint">
          {hasTarget && !done && !spentOut && `осталось отложить ${money(g.target - collected)}`}
          {hasTarget && !done && !spentOut && short && g.withdrawn > 0 && ' · '}
          {short && g.withdrawn > 0 && `потрачено ${money(g.withdrawn)}`}
        </p>
      </div>
      {g.note && <p className="text-xs text-muted">«{g.note}»</p>}
      <div className="mt-auto flex flex-wrap gap-2">
        {g.archived ? (
          <Button size="sm" icon="arrow-up" className="flex-1" onClick={() => onArchive(false)}>
            Вернуть в активные
          </Button>
        ) : spentOut ? (
          <Button size="sm" variant="gold" icon="check" className="flex-1" onClick={() => onArchive(true)}>
            Завершить
          </Button>
        ) : (
          <>
            <Button size="sm" variant="purple" icon="arrow-down" className="flex-1" onClick={() => onTx('deposit')}>
              Пополнить
            </Button>
            <Button size="sm" icon="arrow-up" className="flex-1" onClick={() => onTx('withdrawal')} disabled={g.balance <= 0}>
              {outLabel(g)}
            </Button>
            {onTransfer && g.balance > 0 && (
              <Button size="sm" variant="ghost" icon="arrow-right" className="flex-1" onClick={onTransfer}>
                Перевести
              </Button>
            )}
          </>
        )}
      </div>
    </article>
  )
}
