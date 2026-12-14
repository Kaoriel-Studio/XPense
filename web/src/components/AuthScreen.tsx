import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { api, UNAUTHORIZED_EVENT } from '../api'
import type { AuthStatus, SetupStart } from '../types'
import { errorMessage } from '../lib/store'
import { Avatar, Chest, Icon } from './Icon'
import { Button, Field, FormError, Spinner } from './ui'

export function AuthGate({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus | null>(null)
  const [error, setError] = useState<string | null>(null)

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

  useEffect(() => {
    check()
    const onLost = () => setStatus((s) => (s ? { ...s, authenticated: false } : s))
    window.addEventListener(UNAUTHORIZED_EVENT, onLost)
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onLost)
  }, [check])

  if (status?.authenticated) return <>{children}</>
  return (
    <div className="grid min-h-screen place-items-center px-4 py-10">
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
        ) : status.setup_required ? (
          <SetupForm tokenRequired={status.setup_token_required} onDone={setStatus} />
        ) : (
          <LoginForm onDone={setStatus} />
        )}
      </div>
    </div>
  )
}

function CodeInput({ id, value, onChange, autoFocus }: { id: string; value: string; onChange: (v: string) => void; autoFocus?: boolean }) {
  return (
    <input
      id={id}
      className="pixel-input money text-center !text-2xl tracking-[0.4em]"
      inputMode="numeric"
      autoComplete="one-time-code"
      pattern="[0-9 ]*"
      maxLength={7}
      value={value}
      onChange={(e) => onChange(e.target.value.replace(/[^0-9]/g, '').slice(0, 6))}
      placeholder="000000"
      autoFocus={autoFocus}
      required
    />
  )
}

function LoginForm({ onDone }: { onDone: (s: AuthStatus) => void }) {
  const [phone, setPhone] = useState(() => localStorage.getItem('xpense-phone') ?? '')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const s = await api.login(phone, code)
      try {
        localStorage.setItem('xpense-phone', phone)
      } catch {
      }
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
      <FormError message={error} />
      <Field label="Номер телефона">
        {(id) => <input id={id} className="pixel-input" type="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+7 999 123-45-67" required autoFocus={!phone} />}
      </Field>
      <Field label="Код из приложения-аутентификатора" hint="Google Authenticator, Яндекс Ключ, Aegis, 1Password…">
        {(id) => <CodeInput id={id} value={code} onChange={setCode} autoFocus={!!phone} />}
      </Field>
      <Button variant="gold" icon="check" type="submit" disabled={busy || code.length !== 6}>
        Войти
      </Button>
      <p className="text-[11px] leading-relaxed text-faint">Потеряли доступ к аутентификатору? На сервере выполните <code className="text-muted">xpense reset-auth</code> — данные сохранятся, аккаунт можно будет привязать заново.</p>
    </form>
  )
}

function SetupForm({ tokenRequired, onDone }: { tokenRequired: boolean; onDone: (s: AuthStatus) => void }) {
  const [phone, setPhone] = useState('')
  const [token, setToken] = useState('')
  const [setup, setSetup] = useState<SetupStart | null>(null)
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [copied, setCopied] = useState(false)

  const start = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      setSetup(await api.setupStart(phone, token))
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
      try {
        localStorage.setItem('xpense-phone', setup.phone)
      } catch {
      }
      onDone(s)
    } catch (err) {
      setError(errorMessage(err))
      setCode('')
    } finally {
      setBusy(false)
    }
  }

  if (!setup)
    return (
      <form onSubmit={start} className="panel flex flex-col gap-4 p-5">
        <h2 className="font-pixel text-xl">Создание аккаунта</h2>
        <p className="text-sm text-muted">Первый запуск. Укажите номер телефона — он будет логином, — и привяжите приложение-аутентификатор. Пароль не нужен: вход по коду из приложения.</p>
        <FormError message={error} />
        <Field label="Номер телефона">
          {(id) => <input id={id} className="pixel-input" type="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+7 999 123-45-67" required autoFocus />}
        </Field>
        {tokenRequired && (
          <Field label="Код установки" hint="Значение XPENSE_SETUP_TOKEN из настроек сервера">
            {(id) => <input id={id} className="pixel-input" value={token} onChange={(e) => setToken(e.target.value)} required autoComplete="off" />}
          </Field>
        )}
        <Button variant="gold" icon="arrow-right" type="submit" disabled={busy}>
          Дальше
        </Button>
      </form>
    )

  return (
    <form onSubmit={confirm} className="panel flex flex-col gap-4 p-5">
      <h2 className="font-pixel text-xl">Привяжите аутентификатор</h2>
      <ol className="list-decimal space-y-1 pl-5 text-sm text-muted">
        <li>Откройте Google Authenticator (или любой другой) и добавьте аккаунт по QR-коду.</li>
        <li>Введите 6-значный код, который покажет приложение.</li>
      </ol>
      <div className="flex justify-center">
        <img src={setup.qr} alt="QR-код для приложения-аутентификатора" className="pixelated w-56 bg-white p-2" />
      </div>
      <div className="panel-inset p-2 text-center">
        <div className="label mb-1">Или введите ключ вручную</div>
        <button
          type="button"
          className="money cursor-pointer text-sm break-all text-ink hover:text-gold"
          title="Скопировать"
          onClick={() => {
            navigator.clipboard?.writeText(setup.secret).then(() => setCopied(true))
          }}
        >
          {setup.secret.replace(/(.{4})/g, '$1 ').trim()}
        </button>
        {copied && <div className="text-[11px] text-remain">скопировано</div>}
        <a href={setup.uri} className="mt-1 block text-[11px] text-saved underline md:hidden">
          Открыть в приложении на этом телефоне
        </a>
      </div>
      <FormError message={error} />
      <Field label={`Код для ${setup.phone}`}>{(id) => <CodeInput id={id} value={code} onChange={setCode} autoFocus />}</Field>
      <Button variant="gold" icon="check" type="submit" disabled={busy || code.length !== 6}>
        Подтвердить и войти
      </Button>
      <button type="button" className="cursor-pointer text-xs text-faint hover:text-muted" onClick={() => setSetup(null)}>
        ← Изменить номер
      </button>
    </form>
  )
}
