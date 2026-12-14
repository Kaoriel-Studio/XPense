import { useState, type FormEvent } from 'react'
import { api } from '../api'
import { Icon } from '../components/Icon'
import { InviteLinkBox } from '../components/InviteLinkBox'
import { Button, ConfirmModal, Field, FormError, PageHeader, Panel } from '../components/ui'
import { formatDate } from '../lib/format'
import { personName, useSession } from '../lib/session'
import { errorMessage, useData } from '../lib/store'
import type { FamilyMember, InviteLink } from '../types'

export function FamilyView() {
  const { family } = useSession()
  return (
    <>
      <PageHeader title="Семья" subtitle="Общий бюджет и общий помощник для всей семьи" icon="users" />
      {family ? <FamilyPanel /> : <CreateFamily />}
    </>
  )
}

function CreateFamily() {
  const { reload, switchBudget } = useSession()
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createFamily(name)
      switchBudget('family')
      await reload()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Panel title="Создать семью" icon={<Icon name="castle" size={20} className="text-gold" />}>
        <form onSubmit={submit} className="flex flex-col gap-3">
          <FormError message={error} />
          <Field label="Название" hint="Например, «Ивановы» или «Наш дом»">
            {(id) => <input id={id} className="pixel-input" value={name} onChange={(e) => setName(e.target.value)} maxLength={40} required />}
          </Field>
          <Button variant="gold" icon="check" type="submit" disabled={busy}>
            Создать
          </Button>
        </form>
      </Panel>
      <Panel title="Как это работает" icon={<Icon name="lightbulb" size={20} className="text-gold" />}>
        <ul className="flex flex-col gap-2 text-sm text-muted">
          <li>• У семьи отдельный общий бюджет: доходы, расходы, цели и шаблоны видят и меняют все участники.</li>
          <li>• Переключайтесь между личным и семейным бюджетом кнопкой в верхней панели.</li>
          <li>• Личный бюджет остаётся только вашим — семья его не видит.</li>
          <li>• У семьи общий ИИ-помощник: он знает, кто из вас пишет.</li>
          <li>• Участников зовут по ссылке-приглашению. Уже есть семья? Попросите ссылку и откройте её.</li>
        </ul>
      </Panel>
    </div>
  )
}

function FamilyPanel() {
  const session = useSession()
  const { toast } = useData()
  const family = session.family!
  const owner = family.role === 'owner'
  const [link, setLink] = useState<InviteLink | null>(null)
  const [name, setName] = useState(family.name)
  const [busy, setBusy] = useState(false)
  const [confirm, setConfirm] = useState<'leave' | 'dissolve' | FamilyMember | null>(null)

  const run = async (fn: () => Promise<unknown>, success?: string) => {
    setBusy(true)
    try {
      await fn()
      await session.reload()
      if (success) toast(success, 'success')
      return true
    } catch (e) {
      toast(errorMessage(e), 'error')
      return false
    } finally {
      setBusy(false)
    }
  }

  const leave = () =>
    run(async () => {
      await (confirm === 'dissolve' ? api.dissolveFamily() : api.leaveFamily())
      session.switchBudget('personal')
    }).then(() => setConfirm(null))

  const alone = family.members.length === 1

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_1fr]">
      <Panel title={family.name} icon={<Icon name="castle" size={20} className="text-gold" />}>
        <ul className="flex flex-col divide-y-2 divide-edge">
          {family.members.map((m) => {
            const me = m.id === session.user.id
            return (
              <li key={m.id} className="flex min-w-0 items-center gap-3 py-2.5">
                <Icon name={m.role === 'owner' ? 'crown' : 'user'} size={20} className={m.role === 'owner' ? 'text-gold' : 'text-muted'} />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm text-ink">
                    {personName(m)}
                    {me && <span className="text-faint"> · вы</span>}
                  </div>
                  <div className="truncate text-[11px] text-faint">
                    {m.role === 'owner' ? 'создатель' : 'участник'} · с {formatDate(m.joined_at.slice(0, 10))}
                  </div>
                </div>
                {owner && !me && (
                  <Button size="sm" variant="ghost" icon="user-x" aria-label={`Исключить ${personName(m)}`} onClick={() => setConfirm(m)} disabled={busy}>
                    <span className="hidden sm:inline">Исключить</span>
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
        {owner && (
          <form
            className="mt-4 flex items-end gap-2 border-t-2 border-edge pt-4"
            onSubmit={(e) => {
              e.preventDefault()
              run(() => api.renameFamily(name), 'Название сохранено')
            }}
          >
            <Field label="Название семьи" className="min-w-0 flex-1">
              {(id) => <input id={id} className="pixel-input" value={name} onChange={(e) => setName(e.target.value)} maxLength={40} required />}
            </Field>
            <Button type="submit" icon="check" disabled={busy || name.trim() === family.name}>
              <span className="hidden sm:inline">Сохранить</span>
            </Button>
          </form>
        )}
      </Panel>

      <div className="flex min-w-0 flex-col gap-4">
        <Panel title="Пригласить" icon={<Icon name="user-plus" size={20} className="text-gold" />}>
          <div className="flex flex-col gap-3">
            <p className="text-sm text-muted">Отправьте ссылку близким. Новый человек зарегистрируется по ней, а у кого уже есть аккаунт — просто вступит в семью.</p>
            {link && <InviteLinkBox link={link} note="По ссылке можно вступить несколько раз." />}
            <div className="grid gap-2 sm:grid-cols-2">
              <Button variant="gold" icon="link" className="w-full" disabled={busy} onClick={() => run(async () => setLink(await api.familyInvite()))}>
                {link ? 'Новая ссылка' : 'Создать ссылку'}
              </Button>
              <Button
                variant="ghost"
                icon="close"
                className="w-full"
                disabled={busy}
                onClick={() =>
                  run(async () => {
                    await api.revokeFamilyInvite()
                    setLink(null)
                  }, 'Старые ссылки отключены')
                }
              >
                Отключить ссылки
              </Button>
            </div>
          </div>
        </Panel>

        <Panel title="Выход" icon={<Icon name="logout" size={20} className="text-danger" />}>
          <div className="flex flex-col gap-3">
            <p className="text-sm text-muted">
              {alone
                ? 'Вы единственный участник. Если выйти, семья и её бюджет будут удалены.'
                : owner
                  ? 'Если вы выйдете, создателем станет участник, который вступил раньше всех. Общий бюджет останется у семьи.'
                  : 'Общий бюджет останется у семьи, ваш личный — у вас.'}
            </p>
            <div className="grid gap-2 sm:grid-cols-2">
              <Button variant="ghost" icon="logout" className="w-full" disabled={busy} onClick={() => setConfirm('leave')}>
                Выйти из семьи
              </Button>
              {owner && !alone && (
                <Button variant="red" icon="trash" className="w-full" disabled={busy} onClick={() => setConfirm('dissolve')}>
                  Удалить семью
                </Button>
              )}
            </div>
          </div>
        </Panel>
      </div>

      <ConfirmModal
        open={confirm !== null}
        title={typeof confirm === 'object' && confirm ? 'Исключить участника?' : confirm === 'dissolve' ? 'Удалить семью?' : 'Выйти из семьи?'}
        confirmLabel={typeof confirm === 'object' && confirm ? 'Исключить' : confirm === 'dissolve' ? 'Удалить' : 'Выйти'}
        message={
          typeof confirm === 'object' && confirm
            ? `${personName(confirm)} потеряет доступ к общему бюджету. Его личный бюджет не пострадает.`
            : confirm === 'dissolve' || alone
              ? 'Общий бюджет со всеми доходами, расходами и чатом помощника будет удалён у всех участников. На сервере останется архивная копия.'
              : 'Вы потеряете доступ к общему бюджету. Вернуться можно по новой ссылке-приглашению.'
        }
        busy={busy}
        onClose={() => setConfirm(null)}
        onConfirm={() => {
          if (typeof confirm === 'object' && confirm) {
            const id = confirm.id
            run(() => api.removeMember(id), 'Участник исключён').then(() => setConfirm(null))
          } else leave()
        }}
      />
    </div>
  )
}
