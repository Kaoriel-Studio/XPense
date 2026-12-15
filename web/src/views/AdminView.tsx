import { useCallback, useEffect, useState } from 'react'
import { api } from '../api'
import { Icon } from '../components/Icon'
import { InviteLinkBox } from '../components/InviteLinkBox'
import { UpdateSection } from '../components/UpdateSection'
import { Button, ConfirmModal, FormError, PageHeader, Panel, Spinner } from '../components/ui'
import { formatDate } from '../lib/format'
import { personName, useSession } from '../lib/session'
import { errorMessage, useData } from '../lib/store'
import type { AdminUser, InviteLink } from '../types'

type Pending = { kind: 'reset' | 'delete'; user: AdminUser }

export function AdminView() {
  const { user } = useSession()
  const { toast } = useData()
  const [users, setUsers] = useState<AdminUser[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [invite, setInvite] = useState<InviteLink | null>(null)
  const [reset, setReset] = useState<{ user: AdminUser; link: InviteLink } | null>(null)
  const [pending, setPending] = useState<Pending | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(() => {
    api
      .adminUsers()
      .then(setUsers)
      .catch((e) => setError(errorMessage(e)))
  }, [])

  useEffect(load, [load])

  if (!user.is_admin)
    return (
      <>
        <PageHeader title="Управление" icon="server" />
        <FormError message="Этот раздел доступен только администратору." />
      </>
    )

  const confirmAction = async () => {
    if (!pending) return
    setBusy(true)
    try {
      if (pending.kind === 'reset') {
        const link = await api.adminResetUser(pending.user.id)
        setReset({ user: pending.user, link })
      } else {
        await api.adminDeleteUser(pending.user.id)
        toast('Пользователь удалён', 'success')
      }
      setPending(null)
      load()
    } catch (e) {
      toast(errorMessage(e), 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <PageHeader title="Управление" subtitle="Пользователи сервера и обновления" icon="server" />
      <div className="grid gap-4 lg:grid-cols-[1.4fr_1fr]">
        <Panel title="Пользователи" icon={<Icon name="users" size={20} className="text-gold" />}>
          <FormError message={error} />
          {!users ? (
            <Spinner />
          ) : (
            <ul className="flex flex-col divide-y-2 divide-edge">
              {users.map((u) => (
                <li key={u.id} className="flex flex-col gap-2 py-3 sm:flex-row sm:items-center">
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <Icon name={u.is_admin ? 'crown' : 'user'} size={20} className={u.is_admin ? 'shrink-0 text-gold' : 'shrink-0 text-muted'} />
                    <div className="min-w-0">
                      <div className="truncate text-sm text-ink">
                        {personName(u)}
                        {u.id === user.id && <span className="text-faint"> · вы</span>}
                      </div>
                      <div className="truncate text-[11px] text-faint">
                        {u.phone} · с {formatDate(u.created_at.slice(0, 10))}
                        {u.family_name && <> · семья «{u.family_name}»</>}
                      </div>
                      {!u.active && <div className="text-[11px] text-planned">вход сброшен — ждёт новой регистрации</div>}
                    </div>
                  </div>
                  {!u.is_admin && (
                    <div className="grid grid-cols-2 gap-2 sm:flex">
                      <Button size="sm" variant="ghost" icon="key" onClick={() => setPending({ kind: 'reset', user: u })}>
                        Сбросить вход
                      </Button>
                      <Button size="sm" variant="ghost" icon="trash" onClick={() => setPending({ kind: 'delete', user: u })}>
                        Удалить
                      </Button>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}
          {reset && (
            <div className="mt-3 flex flex-col gap-2">
              <span className="label">Ссылка для {personName(reset.user)}</span>
              <InviteLinkBox link={reset.link} note="По ней человек заново задаст способ входа, его данные сохранятся." />
            </div>
          )}
        </Panel>

        <div className="flex min-w-0 flex-col gap-4">
          <Panel title="Пригласить пользователя" icon={<Icon name="user-plus" size={20} className="text-gold" />}>
            <div className="flex flex-col gap-3">
              <p className="text-sm text-muted">Регистрация только по ссылкам. У нового пользователя будет свой бюджет, шаблоны и помощник. Для семьи удобнее ссылка из раздела «Семья».</p>
              {invite && <InviteLinkBox link={invite} note="Ссылка одноразовая." />}
              <Button
                variant="gold"
                icon="link"
                disabled={busy}
                onClick={() =>
                  api
                    .adminInvite()
                    .then(setInvite)
                    .catch((e) => toast(errorMessage(e), 'error'))
                }
              >
                {invite ? 'Ещё одна ссылка' : 'Создать ссылку'}
              </Button>
            </div>
          </Panel>
          <Panel>
            <UpdateSection />
          </Panel>
        </div>
      </div>

      <ConfirmModal
        open={pending !== null}
        title={pending?.kind === 'reset' ? 'Сбросить вход?' : 'Удалить пользователя?'}
        confirmLabel={pending?.kind === 'reset' ? 'Сбросить' : 'Удалить'}
        message={
          pending?.kind === 'reset'
            ? `${pending ? personName(pending.user) : ''} сразу выйдет на всех устройствах. Вы получите ссылку, по которой он заново задаст пароль или аутентификатор. Данные сохранятся.`
            : `Личный бюджет пользователя будет удалён (на сервере останется архивная копия). Если он был единственным в семье, семья тоже удалится.`
        }
        busy={busy}
        onClose={() => setPending(null)}
        onConfirm={confirmAction}
      />
    </>
  )
}
