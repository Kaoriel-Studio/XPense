import { useState } from 'react'
import { api } from '../api'
import type { Category, Template } from '../types'
import { useData } from '../lib/store'
import { money, plural } from '../lib/format'
import { Badge, Button, COLORS, ConfirmModal, Empty, IconButton, PageHeader, Panel } from '../components/ui'
import { Chest, Icon } from '../components/Icon'
import { CategoryModal, TemplateModal } from '../components/TemplateForms'

type Dialog =
  | { type: 'newTemplate' }
  | { type: 'editTemplate'; template: Template }
  | { type: 'deleteTemplate'; template: Template }
  | { type: 'newCategory' }
  | { type: 'editCategory'; category: Category }
  | { type: 'deleteCategory'; category: Category }

export function TemplatesView({ params }: { params: URLSearchParams }) {
  const { templates, categories, goals, mutate } = useData()
  const [dialog, setDialog] = useState<Dialog | null>(params.has('new') ? { type: 'newTemplate' } : null)
  const close = () => setDialog(null)

  return (
    <>
      <PageHeader
        title="Шаблоны"
        subtitle="Готовые схемы распределения зарплаты и категории расходов"
        icon="copy"
        actions={
          <Button variant="gold" icon="plus" onClick={() => setDialog({ type: 'newTemplate' })}>
            Новый шаблон
          </Button>
        }
      />

      {templates.length === 0 ? (
        <div className="panel mb-6">
          <Empty icon="copy" title="Шаблонов пока нет">
            <p className="max-w-md text-sm text-faint">
              Сохраните повторяющиеся распределения — ипотека, кредит, перевод семье, накопления — и применяйте их к новой зарплате в один клик. Совет: значок сохранения в карточке дохода превращает её
              записи в шаблон.
            </p>
            <Button variant="gold" icon="plus" onClick={() => setDialog({ type: 'newTemplate' })}>
              Создать шаблон
            </Button>
          </Empty>
        </div>
      ) : (
        <div className="mb-6 grid gap-4 md:grid-cols-2">
          {templates.map((t) => (
            <article key={t.id} className="panel flex min-w-0 flex-col p-4">
              <header className="mb-3 flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <h3 className="text-lg font-semibold">{t.name}</h3>
                  <p className="text-xs text-muted">
                    {t.items.length} {plural(t.items.length, 'пункт', 'пункта', 'пунктов')} · <span className="money text-gold">{money(t.total)}</span>
                  </p>
                </div>
                <div className="flex shrink-0">
                  <IconButton icon="pencil" label="Редактировать шаблон" onClick={() => setDialog({ type: 'editTemplate', template: t })} />
                  <IconButton icon="trash" label="Удалить шаблон" onClick={() => setDialog({ type: 'deleteTemplate', template: t })} />
                </div>
              </header>
              <ul className="flex flex-col divide-y-2 divide-edge">
                {t.items.map((it, i) => {
                  const cat = categories.find((c) => c.id === it.category_id)
                  const goal = goals.find((g) => g.id === it.savings_goal_id)
                  return (
                    <li key={it.id ?? i} className="flex items-center gap-3 py-1.5 text-sm">
                      {it.kind === 'savings' ? (
                        <Chest size={18} />
                      ) : (
                        <span style={{ color: cat?.color ?? '#94a3b8' }}>
                          <Icon name={cat?.icon ?? 'receipt'} size={18} />
                        </span>
                      )}
                      <span className="min-w-0 flex-1 truncate">
                        {it.title || `В накопления: ${goal?.name ?? '—'}`}
                        {it.group_name && <span className="hidden text-faint sm:inline"> · {it.group_name}</span>}
                      </span>
                      <span className="hidden max-w-[40%] min-w-0 sm:inline-flex">
                        {it.kind === 'savings' ? <Badge color={COLORS.saved}>{goal?.name ?? 'Накопления'}</Badge> : cat && <Badge color={cat.color}>{cat.name}</Badge>}
                      </span>
                      <span className={`money shrink-0 text-right sm:w-24 ${it.fill_rest ? 'font-pixel text-xs text-remain' : 'text-muted'}`}>{it.fill_rest ? 'остаток' : it.amount ? money(it.amount) : '—'}</span>
                    </li>
                  )
                })}
              </ul>
            </article>
          ))}
        </div>
      )}

      <Panel
        title="Категории"
        icon={<Icon name="list-box" className="text-gold" />}
        actions={
          <Button size="sm" icon="plus" onClick={() => setDialog({ type: 'newCategory' })}>
            Категория
          </Button>
        }
      >
        <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
          {categories.map((c) => (
            <li key={c.id} className="panel-inset flex items-center gap-3 px-3 py-2">
              <span className="flex h-8 w-8 items-center justify-center" style={{ color: c.color, background: `${c.color}22` }}>
                <Icon name={c.icon} size={20} />
              </span>
              <span className="min-w-0 flex-1 truncate font-pixel">{c.name}</span>
              <IconButton icon="pencil" label={`Изменить: ${c.name}`} onClick={() => setDialog({ type: 'editCategory', category: c })} />
              <IconButton icon="trash" label={`Удалить: ${c.name}`} onClick={() => setDialog({ type: 'deleteCategory', category: c })} />
            </li>
          ))}
        </ul>
      </Panel>

      {dialog?.type === 'newTemplate' && <TemplateModal onClose={close} />}
      {dialog?.type === 'editTemplate' && <TemplateModal template={dialog.template} onClose={close} />}
      {dialog?.type === 'newCategory' && <CategoryModal onClose={close} />}
      {dialog?.type === 'editCategory' && <CategoryModal category={dialog.category} onClose={close} />}
      <ConfirmModal
        open={dialog?.type === 'deleteTemplate'}
        title="Удалить шаблон?"
        message={dialog?.type === 'deleteTemplate' && `Удалить «${dialog.template.name}»? Уже распределённые доходы не изменятся.`}
        onClose={close}
        onConfirm={async () => {
          if (dialog?.type !== 'deleteTemplate') return
          const id = dialog.template.id
          close()
          await mutate(() => api.deleteTemplate(id), 'Шаблон удалён')
        }}
      />
      <ConfirmModal
        open={dialog?.type === 'deleteCategory'}
        title="Удалить категорию?"
        message={dialog?.type === 'deleteCategory' && `Удалить «${dialog.category.name}»? Расходы с этой категорией станут «Без категории».`}
        onClose={close}
        onConfirm={async () => {
          if (dialog?.type !== 'deleteCategory') return
          const id = dialog.category.id
          close()
          await mutate(() => api.deleteCategory(id), 'Категория удалена')
        }}
      />
    </>
  )
}
