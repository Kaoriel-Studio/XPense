import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api } from '../api'
import type { AIConfig, AIMessage, AIToolCall } from '../types'
import { errorMessage, useData } from '../lib/store'
import { personName, useSession } from '../lib/session'
import { Icon } from '../components/Icon'
import { Button, Field, FormError, IconButton, PageHeader, Panel, Spinner } from '../components/ui'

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
  create_income: 'Добавил доход',
  add_allocations: 'Добавил статьи',
  update_allocation: 'Изменил статью',
  set_paid: 'Отметил потраченное',
  delete_allocation: 'Удалил статью',
  create_category: 'Создал категорию',
  create_goal: 'Создал цель',
  save_template: 'Сохранил шаблон',
  delete_template: 'Удалил шаблон',
  apply_template: 'Применил шаблон',
  analytics: 'Считаю итоги',
}

const SUGGESTIONS = [
  'Какие конверты ещё не потрачены?',
  'Разложи последнюю зарплату по шаблону «Обычная ЗП»',
  'Проверь категории в последней зарплате и поправь, где не так',
  'Сделай шаблон из последней зарплаты',
  'Сколько я отложил в этом месяце и куда?',
]

export function AssistantView() {
  const { refresh } = useData()
  const session = useSession()
  const me = session.family && session.budget === 'family' ? personName(session.user) : ''
  const [config, setConfig] = useState<AIConfig | null>(null)
  const [showConfig, setShowConfig] = useState(false)
  const [messages, setMessages] = useState<AIMessage[] | null>(null)
  const [text, setText] = useState('')
  const [pending, setPending] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const bottom = useRef<HTMLDivElement>(null)

  useEffect(() => {
    api.aiConfig().then((c) => {
      setConfig(c)
      if (!c.base_url || !c.model) setShowConfig(true)
    })
    api.aiMessages().then(setMessages)
  }, [])
  useEffect(() => {
    bottom.current?.scrollIntoView({ behavior: 'smooth', block: 'end' })
  }, [messages, pending])

  const ready = !!config?.base_url && !!config?.model

  const send = async (msg: string) => {
    msg = msg.trim()
    if (!msg || pending) return
    setPending(msg)
    setText('')
    setError(null)
    try {
      const res = await api.aiChat(msg)
      setMessages((m) => [...(m ?? []), ...res.messages])
      if (res.changed) await refresh()
    } catch (e) {
      setError(errorMessage(e))
      setText(msg)
    } finally {
      setPending(null)
    }
  }

  const results = new Map((messages ?? []).filter((m) => m.role === 'tool').map((m) => [m.tool_call_id, m.content]))

  return (
    <>
      <PageHeader
        title="Помощник"
        subtitle="ИИ, который сам раскладывает зарплату, правит статьи и собирает шаблоны"
        icon="robot"
        actions={
          <div className="flex gap-2">
            {messages && messages.length > 0 && (
              <Button
                variant="ghost"
                icon="trash"
                onClick={async () => {
                  await api.clearAI()
                  setMessages([])
                }}
              >
                Очистить
              </Button>
            )}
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
            {messages.length === 0 && !pending && (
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
            {pending && (
              <>
                <Bubble m={{ id: -1, role: 'user', content: pending, tool_calls: '', tool_call_id: '', author: me, created_at: '' }} results={results} me={me} />
                <div className="flex items-center gap-2 text-sm text-muted">
                  <Icon name="robot" size={18} className="text-gold" />
                  <span className="animate-blink">думает…</span>
                </div>
              </>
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
            disabled={!ready || !!pending}
            aria-label="Сообщение помощнику"
          />
          <Button variant="gold" icon="send" type="submit" disabled={!ready || !!pending || !text.trim()} aria-label="Отправить">
            <span className="hidden sm:inline">Отправить</span>
          </Button>
        </form>
      </Panel>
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
        {m.content && <div className={`panel-inset px-3 py-2 text-sm whitespace-pre-wrap ${m.content.startsWith('⚠') ? 'text-danger' : ''}`}>{m.content}</div>}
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
                {TOOL_LABEL[c.function.name] ?? c.function.name}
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
