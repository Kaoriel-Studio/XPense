import { useLayoutEffect, useRef, useState } from 'react'
import { caretPosition, formatPhone, isCompletePhone } from '../lib/phone'
import type { SetupStart } from '../types'
import { Field } from './ui'

export const MIN_PASSWORD = 8

export function CodeInput({ id, value, onChange, autoFocus }: { id: string; value: string; onChange: (v: string) => void; autoFocus?: boolean }) {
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

export function PhoneField({ value, onChange, autoComplete, autoFocus }: { value: string; onChange: (v: string) => void; autoComplete: 'tel' | 'username'; autoFocus?: boolean }) {
  const ref = useRef<HTMLInputElement>(null)
  const digitsAfter = useRef<number | null>(null)

  useLayoutEffect(() => {
    const input = ref.current
    if (!input) return
    input.setCustomValidity(!value || isCompletePhone(value) ? '' : 'Введите номер полностью')
    if (digitsAfter.current === null) return
    const pos = caretPosition(value, digitsAfter.current)
    input.setSelectionRange(pos, pos)
    digitsAfter.current = null
  })

  return (
    <Field label="Номер телефона" hint="Для России +7 подставится сам. Другая страна — начните с + и кода.">
      {(id) => (
        <input
          ref={ref}
          id={id}
          className="pixel-input money"
          type="tel"
          inputMode="tel"
          autoComplete={autoComplete}
          value={value}
          onChange={(e) => {
            const { value: raw, selectionStart } = e.target
            digitsAfter.current = raw.slice(selectionStart ?? raw.length).replace(/\D/g, '').length
            onChange(formatPhone(raw))
          }}
          placeholder="+7 (999) 123-45-67"
          required
          autoFocus={autoFocus}
        />
      )}
    </Field>
  )
}

export function PasswordField({ label, value, onChange, isNew = false, autoFocus }: { label: string; value: string; onChange: (v: string) => void; isNew?: boolean; autoFocus?: boolean }) {
  const [visible, setVisible] = useState(false)
  return (
    <Field label={label} hint={isNew ? `Не короче ${MIN_PASSWORD} символов` : undefined}>
      {(id) => (
        <div className="flex gap-2">
          <input
            id={id}
            className="pixel-input min-w-0 flex-1"
            type={visible ? 'text' : 'password'}
            autoComplete={isNew ? 'new-password' : 'current-password'}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            minLength={isNew ? MIN_PASSWORD : undefined}
            maxLength={128}
            required
            autoFocus={autoFocus}
          />
          <button type="button" className="cursor-pointer text-xs text-faint hover:text-muted" aria-pressed={visible} onClick={() => setVisible(!visible)}>
            {visible ? 'скрыть' : 'показать'}
          </button>
        </div>
      )}
    </Field>
  )
}

export function AuthenticatorKey({ setup }: { setup: SetupStart }) {
  const [copied, setCopied] = useState(false)
  return (
    <>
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
    </>
  )
}
