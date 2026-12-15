import { useCallback, useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { api, BUDGET_LOST_EVENT, currentBudget, setBudget, UNAUTHORIZED_EVENT, type BudgetKind } from '../api'
import type { AuthStatus, InviteInfo, SetupStart } from '../types'
import { errorMessage } from '../lib/store'
import { clearInviteFromUrl, personName, readInviteToken, SessionContext, type Session } from '../lib/session'
import { Avatar, Chest, Icon } from './Icon'
import { AuthenticatorKey, CodeInput, PasswordField } from './LoginFields'
import { Button, Field, FormError, Spinner, Toggle } from './ui'

export function AuthGate({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [budget, setBudgetState] = useState<BudgetKind>(currentBudget)
  const [invite, setInvite] = useState<string | null>(readInviteToken)

  const check = useCallback(
    () =>
      api
        .authStatus()
        .then((s) => {
          setStatus(s)
          setError(null)
        })
        .catch((e) => setError(errorMessage(e))),
    [],
  )

  const switchBudget = useCallback((b: BudgetKind) => {
    setBudget(b)
    setBudgetState(b)
  }, [])

  useEffect(() => {
    check()
    const onLost = () => setStatus((s) => (s ? { ...s, authenticated: false } : s))
    const onBudgetLost = () => {
      setBudgetState('personal')
      check()
    }
    const onHash = () => {
      const t = readInviteToken()
      if (t) setInvite(t)
    }
    window.addEventListener(UNAUTHORIZED_EVENT, onLost)
    window.addEventListener(BUDGET_LOST_EVENT, onBudgetLost)
    window.addEventListener('hashchange', onHash)
    return () => {
      window.removeEventListener(UNAUTHORIZED_EVENT, onLost)
      window.removeEventListener(BUDGET_LOST_EVENT, onBudgetLost)
      window.removeEventListener('hashchange', onHash)
    }
  }, [check])

  const effectiveBudget: BudgetKind = status?.family ? budget : 'personal'
  if (effectiveBudget !== currentBudget()) setBudget(effectiveBudget)

  const session = useMemo<Session | null>(
    () =>
      status?.authenticated && status.user
        ? { user: status.user, family: status.family, budget: effectiveBudget, switchBudget, setStatus, reload: check }
        : null,
    [status, effectiveBudget, switchBudget, check],
  )

  const dropInvite = () => {
    setInvite(null)
    clearInviteFromUrl()
  }

  if (session && invite)
    return (
      <AuthShell>
        <InviteForMember
          token={invite}
          session={session}
          onDone={(joined) => {
            dropInvite()
            if (joined) {
              switchBudget('family')
              check()
            }
          }}
        />
      </AuthShell>
    )

  if (session) return <SessionContext.Provider value={session}>{children}</SessionContext.Provider>

  return (
    <AuthShell>
      {!status ? (
        error ? (
          <div className="panel flex flex-col items-center gap-3 p-6 text-center">
            <p className="text-sm text-danger">{error}</p>
            <Button icon="undo" onClick={check}>
              Повторить
            </Button>
          </div>
        ) : (
          <Spinner />
        )
      ) : invite ? (
        <InviteSignup token={invite} onDone={setStatus} onCancel={dropInvite} />
      ) : status.setup_required ? (
        <SetupForm tokenRequired={status.setup_token_required} onDone={setStatus} />
      ) : (
        <LoginForm onDone={setStatus} />
      )}
    </AuthShell>
  )
}

function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="grid min-h-dvh place-items-center px-4 pt-[max(2.5rem,env(safe-area-inset-top))] pb-[max(2.5rem,env(safe-area-inset-bottom))]">
      <div className="w-full max-w-md">
        <div className="mb-6 flex flex-col items-center gap-2 text-center">
          <div className="flex items-end gap-2">
            <Avatar size={56} />
            <Chest size={44} open />
          </div>
          <h1 className="flex items-center gap-2 font-pixel text-3xl font-bold text-gold">
            <Icon name="coins" size={30} />
            XPense
          </h1>
        </div>
        {children}
      </div>
    </div>
  )
}

function useInvite(token: string) {
  const [info, setInfo] = useState<InviteInfo | null>(null)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    api
      .inviteInfo(token)
      .then((i) => alive && setInfo(i))
      .catch((e) => alive && setError(errorMessage(e)))
    return () => {
      alive = false
    }
  }, [token])
  return { info, error }
}

function InviteSignup({ token, onDone, onCancel }: { token: string; onDone: (s: AuthStatus) => void; onCancel: () => void }) {
  const { info, error } = useInvite(token)
  if (error)
    return (
      <div className="panel flex flex-col gap-3 p-5">
        <h2 className="font-pixel text-xl">Приглашение не работает</h2>
        <FormError message={error} />
        <Button icon="arrow-right" onClick={onCancel}>
          У меня уже есть аккаунт
        </Button>
      </div>
    )
  if (!info) return <Spinner />
  return (
    <SetupForm
      invite={{ token, info }}
      onDone={(s) => {
        clearInviteFromUrl()
        onDone(s)
      }}
      onCancel={onCancel}
    />
  )
}

function InviteForMember({ token, session, onDone }: { token: string; session: Session; onDone: (joined: boolean) => void }) {
  const { info, error } = useInvite(token)
  const [busy, setBusy] = useState(false)
  const [joinError, setJoinError] = useState<string | null>(null)

  if (error)
    return (
      <div className="panel flex flex-col gap-3 p-5">
        <h2 className="font-pixel text-xl">Приглашение не работает</h2>
        <FormError message={error} />
        <Button icon="arrow-right" onClick={() => onDone(false)}>
          Открыть приложение
        </Button>
      </div>
    )
  if (!info) return <Spinner />

  if (info.kind !== 'family')
    return (
      <div className="panel flex flex-col gap-3 p-5">
        <h2 className="font-pixel text-xl">Это ссылка для другого человека</h2>
        <p className="text-sm text-muted">
          Вы вошли как <b className="text-ink">{personName(session.user)}</b>. Ссылка нужна тому, кого пригласили: пусть откроет её на своём телефоне.
        </p>
        <Button icon="arrow-right" onClick={() => onDone(false)}>
          Открыть приложение
        </Button>
      </div>
    )

  const join = async () => {
    setBusy(true)
    try {
      await api.joinFamily(token)
      onDone(true)
    } catch (e) {
      setJoinError(errorMessage(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="panel flex flex-col gap-4 p-5">
      <h2 className="flex items-center gap-2 font-pixel text-xl">
        <Icon name="users" size={22} className="text-gold" />
        Приглашение в семью
      </h2>
      <p className="text-sm text-muted">
        {info.invited_by ? <b className="text-ink">{info.invited_by}</b> : 'Вас'} {info.invited_by ? 'зовёт вас' : 'зовут'} в семью <b className="text-gold">«{info.family_name}»</b>. Появится общий бюджет и общий ИИ-помощник. Ваш личный бюджет останется только вашим.
      </p>
      {session.family && <FormError message={`Вы уже в семье «${session.family.name}». Чтобы перейти, сначала выйдите из неё в разделе «Семья».`} />}
      <FormError message={joinError} />
      <div className="grid gap-2 sm:grid-cols-2">
        <Button variant="ghost" onClick={() => onDone(false)}>
          Не сейчас
        </Button>
        <Button variant="gold" icon="check" onClick={join} disabled={busy || !!session.family}>
          Вступить
        </Button>
      </div>
    </div>
  )
}

type Method = 'password' | 'totp'

const METHODS: { value: Method; label: string }[] = [
  { value: 'password', label: 'Пароль' },
  { value: 'totp', label: 'Аутентификатор' },
]

function remember(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    return
  }
}

function LoginForm({ onDone }: { onDone: (s: AuthStatus) => void }) {
  const [phone, setPhone] = useState(() => localStorage.getItem('xpense-phone') ?? '')
  const [method, setMethod] = useState<Method>(() => (localStorage.getItem('xpense-login') === 'totp' ? 'totp' : 'password'))
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const s = await api.login(phone, method === 'totp' ? { code } : { password })
      remember('xpense-phone', phone)
      remember('xpense-login', method)
      onDone(s)
    } catch (err) {
      setError(errorMessage(err))
      setCode('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="panel flex flex-col gap-4 p-5">
      <h2 className="font-pixel text-xl">Вход</h2>
      <Toggle
        value={method}
        options={METHODS}
        onChange={(m) => {
          setMethod(m)
          setError(null)
        }}
      />
      <FormError message={error} />
      <Field label="Номер телефона">
        {(id) => <input id={id} className="pixel-input" type="tel" autoComplete="username" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+7 999 123-45-67" required autoFocus={!phone} />}
      </Field>
      {method === 'password' ? (
        <PasswordField label="Пароль" value={password} onChange={setPassword} autoFocus={!!phone} />
      ) : (
        <Field label="Код из приложения-аутентификатора" hint="Google Authenticator, Яндекс Ключ, Aegis, 1Password…">
          {(id) => <CodeInput id={id} value={code} onChange={setCode} autoFocus={!!phone} />}
        </Field>
      )}
      <Button variant="gold" icon="check" type="submit" disabled={busy || (method === 'totp' ? code.length !== 6 : !password)}>
        Войти
      </Button>
      <p className="text-[11px] leading-relaxed text-faint">Забыли пароль или потеряли телефон? Попросите администратора сбросить вход — он пришлёт ссылку, данные сохранятся. Администратор сбрасывает свой вход командой <code className="text-muted">xpense reset-auth</code> на сервере.</p>
    </form>
  )
}

function SetupForm({
  tokenRequired = false,
  invite,
  onDone,
  onCancel,
}: {
  tokenRequired?: boolean
  invite?: { token: string; info: InviteInfo }
  onDone: (s: AuthStatus) => void
  onCancel?: () => void
}) {
  const [name, setName] = useState(invite?.info.user_name ?? '')
  const [phone, setPhone] = useState('')
  const [token, setToken] = useState('')
  const [setup, setSetup] = useState<SetupStart | null>(null)
  const [method, setMethod] = useState<Method>('password')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const start = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const account = invite ? { name, phone, invite: invite.token } : { name, phone, setup_token: token }
      if (method === 'password') {
        const s = await api.register({ ...account, password })
        remember('xpense-phone', phone)
        remember('xpense-login', method)
        onDone(s)
        return
      }
      setSetup(await api.setupStart(account))
      setError(null)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const confirm = async (e: FormEvent) => {
    e.preventDefault()
    if (!setup) return
    setBusy(true)
    try {
      const s = await api.setupConfirm(setup.pending_id, code)
      remember('xpense-phone', setup.phone)
      remember('xpense-login', 'totp')
      onDone(s)
    } catch (err) {
      setError(errorMessage(err))
      setCode('')
    } finally {
      setBusy(false)
    }
  }

  const kind = invite?.info.kind
  const title = kind === 'reset' ? 'Новый вход' : kind ? 'Регистрация' : 'Создание аккаунта'
  const intro =
    kind === 'family'
      ? `Вас пригласили в семью «${invite?.info.family_name}». Создайте аккаунт: у вас будет личный бюджет и общий семейный.`
      : kind === 'reset'
        ? 'Администратор сбросил ваш вход. Укажите номер и заново выберите, как входить, — все данные на месте.'
        : kind === 'register'
          ? `${invite?.info.invited_by || 'Администратор'} приглашает вас в XPense. Номер телефона будет логином.`
          : 'Первый запуск: вы станете администратором. Номер телефона будет логином.'

  if (!setup)
    return (
      <form onSubmit={start} className="panel flex flex-col gap-4 p-5">
        <h2 className="font-pixel text-xl">{title}</h2>
        <p className="text-sm text-muted">{intro}</p>
        <FormError message={error} />
        <Field label="Как вас зовут" hint="Видно участникам семьи и помощнику">
          {(id) => <input id={id} className="pixel-input" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} maxLength={40} required autoFocus />}
        </Field>
        <Field label="Номер телефона">
          {(id) => <input id={id} className="pixel-input" type="tel" autoComplete={method === 'password' ? 'username' : 'tel'} value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+7 999 123-45-67" required />}
        </Field>
        <Field
          label="Как будете входить"
          hint={method === 'password' ? 'Аутентификатор можно подключить позже в настройках.' : 'Пароль не нужен — вход по коду из приложения-аутентификатора.'}
        >
          {() => <Toggle value={method} onChange={setMethod} options={METHODS} />}
        </Field>
        {method === 'password' && <PasswordField label="Пароль" value={password} onChange={setPassword} isNew />}
        {tokenRequired && (
          <Field label="Код установки" hint="Значение XPENSE_SETUP_TOKEN из настроек сервера">
            {(id) => <input id={id} className="pixel-input" value={token} onChange={(e) => setToken(e.target.value)} required autoComplete="off" />}
          </Field>
        )}
        <Button variant="gold" icon="arrow-right" type="submit" disabled={busy}>
          {method === 'password' ? 'Зарегистрироваться' : 'Дальше'}
        </Button>
        {onCancel && (
          <button type="button" className="cursor-pointer text-xs text-faint hover:text-muted" onClick={onCancel}>
            У меня уже есть аккаунт — войти
          </button>
        )}
      </form>
    )

  return (
    <form onSubmit={confirm} className="panel flex flex-col gap-4 p-5">
      <h2 className="font-pixel text-xl">Привяжите аутентификатор</h2>
      <AuthenticatorKey setup={setup} />
      <FormError message={error} />
      <Field label={`Код для ${setup.phone}`}>{(id) => <CodeInput id={id} value={code} onChange={setCode} autoFocus />}</Field>
      <Button variant="gold" icon="check" type="submit" disabled={busy || code.length !== 6}>
        Подтвердить и войти
      </Button>
      <button type="button" className="cursor-pointer text-xs text-faint hover:text-muted" onClick={() => setSetup(null)}>
        ← Назад
      </button>
    </form>
  )
}
