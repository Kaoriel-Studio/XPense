import { useState } from 'react'
import { inviteUrl } from '../api'
import { formatDate } from '../lib/format'
import type { InviteLink } from '../types'
import { Button } from './ui'

export function InviteLinkBox({ link, note }: { link: InviteLink; note: string }) {
  const url = inviteUrl(link.token)
  const [copied, setCopied] = useState(false)
  const share = typeof navigator.share === 'function'
  return (
    <div className="panel-inset flex min-w-0 flex-col gap-2 p-3">
      <input className="pixel-input money w-full min-w-0 !text-xs" readOnly value={url} onFocus={(e) => e.target.select()} aria-label="Ссылка-приглашение" />
      <div className="grid grid-cols-2 gap-2">
        <Button
          size="sm"
          icon={copied ? 'check' : 'copy'}
          className="w-full"
          onClick={() => {
            navigator.clipboard?.writeText(url).then(() => setCopied(true))
          }}
        >
          {copied ? 'Скопировано' : 'Копировать'}
        </Button>
        <Button size="sm" icon="send" className="w-full" disabled={!share} onClick={() => navigator.share?.({ title: 'XPense', url }).catch(() => undefined)}>
          Отправить
        </Button>
      </div>
      <p className="text-[11px] leading-relaxed text-faint">
        {note} Действует до {formatDate(link.expires_at.slice(0, 10))}. Ссылка показывается один раз.
      </p>
    </div>
  )
}
