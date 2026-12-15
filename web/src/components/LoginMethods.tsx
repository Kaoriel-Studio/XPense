import { useState, type FormEvent } from 'react'
import { api } from '../api'
import { useSession } from '../lib/session'
import { errorMessage, useData } from '../lib/store'
import type { AuthStatus, IdentityProof, SetupStart } from '../types'
import { AuthenticatorKey, CodeInput, PasswordField } from './LoginFields'
import { Button, Field, FormError, Modal } from './ui'

export function LoginMethodsModal({ onClose }: { onClose: () => void }) {
  const session = useSession()
  const { toast } = useData()
  const { has_password: hasPassword, has_totp: hasTotp } = session.user
  const [proof, setProof] = useState('')
  const [password, setPassword] = useState('')
  const [setup, setSetup] = useState<SetupStart | null>(null)
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const identity = (): IdentityProof => (hasTotp && /^\d{6}$/.test(proof) ? { code: proof } : { password: proof })

  const run = async (fn: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await fn()
    } catch (e) {
      setError(errorMessage(e))
    } finally {
      setBusy(false)
    }
  }

  const done = (s: AuthStatus, message: string) => {
    session.setStatus(s)
    setProof('')
    setPassword('')
    setSetup(null)
    setCode('')
    toast(message, 'success')
  }

  const savePassword = (e: FormEvent) => {
    e.preventDefault()
    run(async () => done(await api.changePassword(password, identity()), 'Пароль сохранён'))
  }

  const confirmCode = (e: FormEvent) => {
    e.preventDefault()
    if (!setup) return
    run(async () => done(await api.totpConfirm(setup.pending_id, code), 'Аутентификатор подключён'))
  }

  const proofLabel = hasPassword && hasTotp ? 'Текущий пароль или код из аутентификатора' : hasPassword ? 'Текущий пароль' : 'Код из аутентификатора'

  return (
    <Modal open onClose={onClose} title="Способы входа" icon="key">
      <FormError message={error} />
      {setup ? (
        <form onSubmit={confirmCode} className="flex flex-col gap-4">
          <AuthenticatorKey setup={setup} />
          <Field label="Код из приложения">{(id) => <CodeInput id={id} value={code} onChange={setCode} autoFocus />}</Field>
          <Button variant="gold" icon="check" type="submit" disabled={busy || code.length !== 6}>
            Подключить
          </Button>
        </form>
      ) : (
        <form onSubmit={savePassword} className="flex flex-col gap-4">
          <p className="text-sm text-muted">
            Пароль: <b className="text-ink">{hasPassword ? 'задан' : 'не задан'}</b>. Аутентификатор: <b className="text-ink">{hasTotp ? 'подключён' : 'не подключён'}</b>.
            {hasTotp && ' Войти можно по коду, без пароля.'}
          </p>
          <PasswordField label={proofLabel} value={proof} onChange={setProof} />
          <PasswordField label={hasPassword ? 'Новый пароль' : 'Придумайте пароль'} value={password} onChange={setPassword} isNew />
          <Button variant="gold" icon="check" type="submit" disabled={busy}>
            {hasPassword ? 'Сменить пароль' : 'Задать пароль'}
          </Button>
          <div className="flex flex-col gap-2 border-t-2 border-edge pt-3">
            {hasTotp ? (
              <>
                <Button
                  variant="ghost"
                  disabled={busy || !hasPassword || !proof}
                  onClick={() => run(async () => done(await api.totpDisable(proof), 'Аутентификатор отключён'))}
                >
                  Отключить аутентификатор
                </Button>
                <p className="text-[11px] text-faint">{hasPassword ? 'Чтобы отключить, введите текущий пароль в первое поле.' : 'Сначала задайте пароль — иначе войти будет нечем.'}</p>
              </>
            ) : (
              <>
                <Button variant="ghost" icon="key" disabled={busy || !proof} onClick={() => run(async () => setSetup(await api.totpStart(identity())))}>
                  Подключить аутентификатор
                </Button>
                <p className="text-[11px] text-faint">Необязательно. С ним можно входить по коду, не вводя пароль. Сначала введите текущий пароль в первое поле.</p>
              </>
            )}
          </div>
        </form>
      )}
    </Modal>
  )
}
