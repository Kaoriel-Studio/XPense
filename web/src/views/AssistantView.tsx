import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { api } from '../api'
import type { AIChat, AIConfig, AIMessage, AIToolCall } from '../types'
import { mergeMessages, wasSaved } from '../lib/chat'
import { errorMessage, useData } from '../lib/store'
import { personName, useSession } from '../lib/session'
import { Icon } from '../components/Icon'
import { Markdown } from '../components/Markdown'
import { formatDate } from '../lib/format'
import { Button, ConfirmModal, Field, FormError, IconButton, Modal, PageHeader, Panel, Spinner } from '../components/ui'

const PRESETS = [
  { label: 'OpenAI', url: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
  { label: 'OpenRouter', url: 'https://openrouter.ai/api/v1', model: 'anthropic/claude-sonnet-4.5' },
  { label: 'DeepSeek', url: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  { label: 'Ollama', url: 'http://localhost:11434/v1', model: 'qwen2.5:7b' },
  { label: 'LM Studio', url: 'http://localhost:1234/v1', model: 'local-model' },
]

const TOOL_LABEL: Record<string, string> = {
  get_overview: 'Смотрю сводку',
  list_incomes: 'Читаю доходы',
  search_allocations: 'Ищу статьи',
  goal_history: 'Смотрю историю цели',
  create_income: 'Добавил доход',
  update_income: 'Изменил доход',
  spend_from_envelope: 'Списал из конверта',
  move_money: 'Перенёс деньги',
  add_allocations: 'Добавил статьи',
  update_allocation: 'Изменил статью',
  set_paid: 'Отметил потраченное',
  delete_allocation: 'Удалил статью',
  create_category: 'Создал категорию',
  create_goal: 'Создал цель',
  update_goal: 'Изменил цель',
  goal_transaction: 'Записал операцию по цели',
  transfer_between_goals: 'Перевёл между целями',
  spend_from_goal: 'Записал расход из цели',
  link_goal_withdrawal: 'Учёл снятие в доходе',
  goal_to_envelope: 'Перевёл из цели в бюджет',
  expense_to_goal: 'Перевёл в цель',
  delete_goal_transaction: 'Отменил операцию по цели',
  save_template: 'Сохранил шаблон',
  delete_template: 'Удалил шаблон',
  apply_template: 'Применил шаблон',
  analytics: 'Считаю итоги',
}

const READS = new Set(['get_overview', 'list_incomes', 'search_allocations', 'goal_history', 'analytics'])

function toolLabel(name: string, failed: boolean) {
  const label = TOOL_LABEL[name]
  if (!label) return name
  return failed && !READS.has(name) ? `Не ${label[0].toLowerCase()}${label.slice(1)}` : label
}

const SUGGESTIONS = [
  'Запиши расход 500 на продукты из конверта «Продукты»',
  'Какие конверты ещё не потрачены?',
  'Разложи последнюю зарплату по шаблону «Обычная ЗП»',
  'Проверь категории в последней зарплате и поправь, где не так',
  'Сделай шаблон из последней зарплаты',
  'Сколько я отложил в этом месяце и куда?',
]

export function AssistantView() {
  const { refresh, toast } = useData()
  const session = useSession()
  const me = session.family && session.budget === 'family' ? personName(session.user) : ''
  const [config, setConfig] = useState<AIConfig | null>(null)
  const [showConfig, setShowConfig] = useState(false)
  const [messages, setMessages] = useState<AIMessage[] | null>(null)
  const [text, setText] = useState('')
  const [pending, setPending] = useState<{ chat: number; text: string; after: number } | null>(null)
  const [chats, setChats] = useState<AIChat[]>([])
  const [chatId, setChatId] = useState(0)
  const [showHistory, setShowHistory] = useState(false)
  const [deleting, setDeleting] = useState<AIChat | null>(null)
  const active = useRef(0)
  const unsent = useRef(new Map<number, { text: string; error: string }>())
  const [error, setError] = useState<string | null>(null)
  const bottom = useRef<HTMLDivElement>(null)

  useEffect(() => {
    api.aiConfig().then((c) => {
      setConfig(c)
      if (!c.base_url || !c.model) setShowConfig(true)
    })
  }, [])

  const openChat = useCallback((id: number) => {
    active.current = id
    setChatId(id)
    setShowHistory(false)
    const failed = unsent.current.get(id)
    unsent.current.delete(id)
    setError(failed?.error ?? null)
    if (failed) setText((t) => t || failed.text)
    if (!id) return setMessages([])
    setMessages(null)
    api
      .aiMessages(id)
      .then((m) => active.current === id && setMessages((old) => mergeMessages(old, m)))
      .catch((e) => {
        if (active.current !== id) return
        setMessages([])
        setError(errorMessage(e))
      })
  }, [])

  const loadChats = useCallback(async () => {
    const list = await api.aiChats()
    setChats(list)
    return list
  }, [])

  useEffect(() => {
    loadChats()
      .then((list) => openChat(list[0]?.id ?? 0))
      .catch((e) => {
        setMessages([])
        setError(errorMessage(e))
      })
  }, [loadChats, openChat])
  useEffect(() => {
    bottom.current?.scrollIntoView({ behavior: 'smooth', block: 'end' })
  }, [messages, pending])

  const ready = !!config?.base_url && !!config?.model

  const answering = !pending && chats.some((c) => c.id === chatId && c.busy)
  useEffect(() => {
    if (!answering) return
    const timer = setInterval(async () => {
      try {
        const list = await api.aiChats()
        const fresh = await api.aiMessages(chatId)
        if (active.current === chatId) setMessages((old) => mergeMessages(old, fresh))
        setChats(list)
        if (!list.some((c) => c.id === chatId && c.busy)) {
          setError(null)
          await refresh()
        }
      } catch {
        return
      }
    }, 2500)
    return () => clearInterval(timer)
  }, [answering, chatId, refresh])

  const send = async (msg: string) => {
    msg = msg.trim()
    if (!msg || pending || answering || !messages) return
    let chat = chatId
    const after = messages.at(-1)?.id ?? 0
    setPending({ chat, text: msg, after })
    setText('')
    setError(null)
    try {
      if (!chat) {
        chat = (await api.createAIChat(msg)).id
        setPending({ chat, text: msg, after })
        if (active.current === 0) {
          active.current = chat
          setChatId(chat)
        }
        loadChats().catch(() => undefined)
      }
      const res = await api.aiChat(chat, msg)
      if (active.current === chat) setMessages((m) => mergeMessages(m, res.messages))
      if (res.changed) await refresh()
    } catch (e) {
      const stored = chat ? await api.aiMessages(chat).catch(() => null) : []
      const saved = stored !== null && wasSaved(stored, msg, after)
      const reason = errorMessage(e)
      const note = saved
        ? `Связь прервалась (${reason}), но сообщение дошло — не отправляйте его повторно.`
        : stored
          ? reason
          : `${reason} Сообщение могло дойти — проверьте чат, прежде чем отправлять ещё раз.`
      if (active.current === chat) {
        if (stored) setMessages((m) => mergeMessages(m, stored))
        setError(note)
        if (!saved) setText((t) => t || msg)
      } else {
        unsent.current.set(chat, { text: saved ? '' : msg, error: note })
        toast(`Чат «${msg.slice(0, 30)}»: ${note}`, 'error')
      }
      if (saved) await refresh()
    } finally {
      await loadChats().catch(() => undefined)
      setPending(null)
    }
  }

  const removeChat = async () => {
    if (!deleting) return
    const id = deleting.id
    setDeleting(null)
    try {
      await api.deleteAIChat(id)
      const list = await loadChats()
      if (id === active.current) openChat(list[0]?.id ?? 0)
    } catch (e) {
      setError(errorMessage(e))
    }
  }

  const mine = pending?.chat === chatId ? pending : null
  const waiting = mine && !wasSaved(messages ?? [], mine.text, mine.after) ? mine.text : null
  const thinking = !!mine || answering

  const results = new Map((messages ?? []).filter((m) => m.role === 'tool').map((m) => [m.tool_call_id, m.content]))

  return (
    <>
      <PageHeader
        title="Помощник"
        subtitle="ИИ, который сам раскладывает зарплату, правит статьи и собирает шаблоны"
        icon="robot"
        actions={
          <div className="flex flex-wrap gap-2">
            <Button variant="gold" icon="plus" disabled={!chatId} onClick={() => openChat(0)}>
              Новый чат
            </Button>
            <Button variant="ghost" icon="script" disabled={chats.length === 0} onClick={() => setShowHistory(true)}>
              История
            </Button>
            <Button icon="settings-cog" onClick={() => setShowConfig((v) => !v)}>
              Подключение
            </Button>
          </div>
        }
      />

      {showConfig && config && (
        <ConfigPanel
          config={config}
          onSaved={(c) => {
            setConfig(c)
            if (c.base_url && c.model) setShowConfig(false)
          }}
        />
      )}

      <Panel className="flex min-h-[50vh] flex-col">
        {!messages ? (
          <Spinner />
        ) : (
          <div className="flex flex-1 flex-col gap-3">
            {messages.length === 0 && !thinking && (
              <div className="flex flex-1 flex-col items-center justify-center gap-3 py-8 text-center">
                <Icon name="robot-happy" size={48} className="text-gold" />
                <p className="max-w-md text-sm text-muted">
                  Пишите обычным языком: «разложи зарплату как в прошлый раз», «перенеси подарки в группу Сбер», «отметь продукты потраченными». Помощник видит ваши данные и меняет их сам — изменения сразу появятся в приложении.
                </p>
                {ready && (
                  <div className="flex max-w-xl flex-wrap justify-center gap-2">
                    {SUGGESTIONS.map((s) => (
                      <button key={s} type="button" className="panel-inset cursor-pointer px-3 py-1.5 text-xs text-ink hover:text-gold" onClick={() => send(s)}>
                        {s}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}
            {messages.map((m) => (m.role === 'tool' ? null : <Bubble key={m.id} m={m} results={results} me={me} />))}
            {waiting && <Bubble m={{ id: -1, chat_id: chatId, role: 'user', content: waiting, tool_calls: '', tool_call_id: '', author: me, created_at: '' }} results={results} me={me} />}
            {thinking && (
              <div className="flex items-center gap-2 text-sm text-muted">
                <Icon name="robot" size={18} className="text-gold" />
                <span className="animate-blink">думает…</span>
              </div>
            )}
            <div ref={bottom} />
          </div>
        )}

        <FormError message={error} />
        <form
          className="mt-4 flex items-end gap-2 border-t-4 border-edge pt-4"
          onSubmit={(e: FormEvent) => {
            e.preventDefault()
            send(text)
          }}
        >
          <textarea
            className="pixel-input min-h-11 flex-1 resize-none"
            rows={Math.min(5, Math.max(1, text.split('\n').length))}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault()
                send(text)
              }
            }}
            placeholder={ready ? 'Например: разложи последнюю зарплату по шаблону' : 'Сначала настройте подключение'}
            disabled={!ready || !!pending || answering}
            aria-label="Сообщение помощнику"
          />
          <Button variant="gold" icon="send" type="submit" disabled={!ready || !!pending || answering || !text.trim()} aria-label="Отправить">
            <span className="hidden sm:inline">Отправить</span>
          </Button>
        </form>
      </Panel>

      <Modal open={showHistory} onClose={() => setShowHistory(false)} title="История чатов" icon="script">
        <ul className="flex flex-col divide-y-2 divide-edge">
          {chats.map((c) => (
            <li key={c.id} className="flex items-center gap-2 py-1">
              <button type="button" aria-current={c.id === chatId} className="min-w-0 flex-1 cursor-pointer py-1 text-left hover:text-gold" onClick={() => openChat(c.id)}>
                <span className={`block truncate text-sm ${c.id === chatId ? 'text-gold' : ''}`}>{c.title}</span>
                <span className="block text-[11px] text-faint">{formatDate(c.updated_at.slice(0, 10))}</span>
              </button>
              {pending?.chat !== c.id && !c.busy && <IconButton icon="trash" label="Удалить чат" onClick={() => setDeleting(c)} />}
            </li>
          ))}
        </ul>
        {chats.length === 0 && <p className="text-sm text-faint">Чатов пока нет.</p>}
      </Modal>
      <ConfirmModal
        open={!!deleting}
        title="Удалить чат?"
        message={deleting && `«${deleting.title}» удалится вместе с перепиской. Сделанные помощником изменения в бюджете останутся.`}
        onClose={() => setDeleting(null)}
        onConfirm={removeChat}
      />
    </>
  )
}

function Bubble({ m, results, me }: { m: AIMessage; results: Map<string, string>; me: string }) {
  const calls: AIToolCall[] = m.tool_calls ? JSON.parse(m.tool_calls) : []
  if (m.role === 'user') {
    const mine = !m.author || m.author === me
    return (
      <div className={`flex flex-col gap-0.5 ${mine ? 'items-end' : 'items-start'}`}>
        {m.author && !mine && <span className="px-1 text-[11px] text-muted">{m.author}</span>}
        <div className={`max-w-[85%] px-3 py-2 text-sm break-words whitespace-pre-wrap ${mine ? 'bg-saved-dark text-white' : 'bg-panel-3 text-ink'}`}>{m.content}</div>
      </div>
    )
  }
  return (
    <div className="flex gap-2">
      <Icon name="robot" size={20} className="mt-1 text-gold" />
      <div className="flex min-w-0 max-w-[90%] flex-col gap-1.5">
        {m.content && (
          <div className={`panel-inset px-3 py-2 text-sm ${m.content.startsWith('⚠') ? 'text-danger' : ''}`}>
            <Markdown text={m.content} />
          </div>
        )}
        {calls.map((c) => {
          const raw = results.get(c.id) ?? ''
          let failed = ''
          try {
            failed = (JSON.parse(raw) as { error?: string }).error ?? ''
          } catch {
          }
          return (
            <details key={c.id} className="text-[11px]">
              <summary className={`cursor-pointer list-none ${failed ? 'text-danger' : 'text-muted'}`}>
                <Icon name={failed ? 'warning-diamond' : 'check'} size={12} className="mr-1 inline" />
                {toolLabel(c.function.name, !!failed)}
                {failed && `: ${failed}`}
              </summary>
              <pre className="mt-1 max-h-48 overflow-auto bg-bg-deep p-2 text-[10px] whitespace-pre-wrap text-faint">
                {c.function.arguments}
                {'\n→ '}
                {raw.slice(0, 2000)}
              </pre>
            </details>
          )
        })}
      </div>
    </div>
  )
}

function ConfigPanel({ config, onSaved }: { config: AIConfig; onSaved: (c: AIConfig) => void }) {
  const [url, setUrl] = useState(config.base_url)
  const [model, setModel] = useState(config.model)
  const [key, setKey] = useState('')
  const [prompt, setPrompt] = useState(config.system_prompt)
  const [error, setError] = useState<string | null>(null)
  const [note, setNote] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const save = async (test: boolean) => {
    setBusy(true)
    setError(null)
    setNote(null)
    try {
      const c = await api.saveAIConfig({ base_url: url, model, system_prompt: prompt, ...(key ? { api_key: key } : {}) })
      setKey('')
      if (test) {
        const r = await api.testAI()
        setNote(`Модель ответила: «${r.reply.slice(0, 80)}»`)
      }
      onSaved(c)
    } catch (e) {
      setError(errorMessage(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Panel title="Подключение к модели" icon={<Icon name="robot" className="text-gold" />} className="mb-4">
      <div className="flex flex-col gap-4">
        <p className="text-xs text-muted">Подойдёт любой OpenAI-совместимый API с поддержкой вызова инструментов (tools): облачный или локальный.</p>
        <div className="flex flex-wrap gap-2">
          {PRESETS.map((p) => (
            <button
              key={p.label}
              type="button"
              className={`panel-inset cursor-pointer px-3 py-1 text-xs ${url === p.url ? 'text-gold' : 'text-ink hover:text-gold'}`}
              onClick={() => {
                setUrl(p.url)
                if (!model || PRESETS.some((x) => x.model === model)) setModel(p.model)
              }}
            >
              {p.label}
            </button>
          ))}
        </div>
        <FormError message={error} />
        {note && <p className="text-sm text-remain">{note}</p>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Адрес API (base URL)">
            {(id) => <input id={id} className="pixel-input" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://api.openai.com/v1" />}
          </Field>
          <Field label="Модель">{(id) => <input id={id} className="pixel-input" value={model} onChange={(e) => setModel(e.target.value)} placeholder="gpt-4o-mini" />}</Field>
        </div>
        <Field label="API-ключ" hint={config.has_key ? `Сохранён (${config.key_hint}). Оставьте пустым, чтобы не менять.` : 'Для локальных моделей можно не указывать.'}>
          {(id) => (
            <div className="flex gap-2">
              <input id={id} className="pixel-input" type="password" autoComplete="off" value={key} onChange={(e) => setKey(e.target.value)} placeholder={config.has_key ? '••••••••' : 'sk-…'} />
              {config.has_key && (
                <IconButton
                  icon="trash"
                  label="Удалить ключ"
                  onClick={async () => {
                    const c = await api.saveAIConfig({ base_url: url, model, system_prompt: prompt, api_key: '' })
                    onSaved(c)
                  }}
                />
              )}
            </div>
          )}
        </Field>
        <Field
          label="Системный промпт"
          hint={
            <span className="flex flex-wrap items-center justify-between gap-2">
              <span>{prompt.trim() === config.default_system_prompt.trim() ? 'Стандартный. Допишите свои правила, например «подарки — резерв, а не расход».' : 'Изменён. Дата и валюта добавляются к нему автоматически.'}</span>
              {prompt.trim() !== config.default_system_prompt.trim() && (
                <button type="button" className="text-gold underline-offset-2 hover:underline" onClick={() => setPrompt(config.default_system_prompt)}>
                  Вернуть стандартный
                </button>
              )}
            </span>
          }
        >
          {(id) => <textarea id={id} className="pixel-input min-h-64 font-mono text-xs leading-relaxed" value={prompt} onChange={(e) => setPrompt(e.target.value)} maxLength={20000} spellCheck={false} />}
        </Field>
        <div className="flex flex-wrap gap-2">
          <Button variant="gold" icon="check" onClick={() => save(false)} disabled={busy || !url || !model}>
            Сохранить
          </Button>
          <Button icon="zap" onClick={() => save(true)} disabled={busy || !url || !model}>
            Сохранить и проверить
          </Button>
          {busy && <span className="animate-blink self-center text-sm text-muted">проверяю…</span>}
        </div>
        <p className="text-[11px] text-faint">Ключ хранится только на вашем сервере и не попадает в выгрузку базы.</p>
      </div>
    </Panel>
  )
}
