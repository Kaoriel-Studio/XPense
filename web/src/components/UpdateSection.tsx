import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../api'
import { errorMessage, useData } from '../lib/store'
import { formatDate } from '../lib/format'
import type { UpdateStatus } from '../types'
import { Button } from './ui'

const POLL_MS = 3000

const isWorking = (s: UpdateStatus) => s.pending || s.state === 'updating' || s.state === 'checking'

export function UpdateSection() {
  const { toast } = useData()
  const [status, setStatus] = useState<UpdateStatus | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [sending, setSending] = useState(false)
  const startSha = useRef('')

  const load = useCallback(async () => {
    const next = await api.updateStatus().catch(() => null)
    if (!next) return
    if (!startSha.current) startSha.current = next.current.sha
    else if (next.state === 'idle' && !next.pending && next.current.sha !== startSha.current) {
      window.location.reload()
      return
    }
    setStatus(next)
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const working = status !== null && isWorking(status)

  useEffect(() => {
    if (!working) return
    const timer = window.setInterval(() => void load(), POLL_MS)
    return () => window.clearInterval(timer)
  }, [working, load])

  const send = async (action: () => Promise<unknown>) => {
    setSending(true)
    setConfirming(false)
    try {
      await action()
      await load()
    } catch (e) {
      toast(errorMessage(e), 'error')
    } finally {
      setSending(false)
    }
  }

  if (!status) return null

  return (
    <div className="flex flex-col gap-2">
      <span className="label">Обновление</span>
      {!status.enabled ? (
        <p className="text-[11px] leading-relaxed text-faint">
          Обновление из приложения не настроено. Выполните на сервере в папке проекта: <code className="text-muted">sudo sh deploy/updater/install.sh</code>
        </p>
      ) : (
        <>
          <div className="text-xs text-muted">
            Версия <b className="text-ink">{status.current.sha}</b>
            {status.current.date && <> от {formatDate(status.current.date.slice(0, 10))}</>}
            <div className="truncate text-faint">{status.current.subject}</div>
          </div>
          {status.behind > 0 && !working && (
            <ul className="max-h-28 overflow-y-auto border-2 border-edge p-2 text-[11px] leading-relaxed text-muted">
              {status.changes.map((change, i) => (
                <li key={`${i}-${change}`}>• {change}</li>
              ))}
            </ul>
          )}
          <p className={`text-[11px] leading-relaxed ${status.state === 'failed' ? 'text-danger' : 'text-faint'}`} aria-live="polite">
            {working
              ? status.message || 'Отправляю запрос на сервер…'
              : status.message || (status.behind > 0 ? `Доступно изменений: ${status.behind}` : 'Установлена последняя версия')}
          </p>
          <div className="grid gap-2 sm:grid-cols-2">
            <Button className="w-full" icon="reload" disabled={sending || working} onClick={() => void send(api.checkUpdate)}>
              Проверить
            </Button>
            {confirming ? (
              <Button variant="gold" className="w-full" icon="check" disabled={sending || working} onClick={() => void send(api.applyUpdate)}>
                Да, обновить
              </Button>
            ) : (
              <Button variant="gold" className="w-full" icon="download" disabled={sending || working || status.behind === 0} onClick={() => setConfirming(true)}>
                Обновить
              </Button>
            )}
          </div>
          {confirming && <p className="text-[11px] leading-relaxed text-faint">Приложение перезапустится. Перед этим сохранится копия базы.</p>}
        </>
      )}
    </div>
  )
}
