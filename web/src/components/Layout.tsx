import { useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, backupUrl } from '../api'
import { personName, useSession } from '../lib/session'
import { LoginMethodsModal } from './LoginMethods'
import { href, type RouteName } from '../lib/router'
import { errorMessage, useData } from '../lib/store'
import { money } from '../lib/format'
import { Hero, equippedTitle } from '../lib/game'
import { Gems } from '../views/HeroView'
import { Icon } from './Icon'
import { Button, ConfirmModal, Field, FormError, Modal, Toggle } from './ui'
import { POPULAR_CURRENCIES, allCurrencies, currencyName, currencySample, isCurrencyCode } from '../lib/currency'

const NAV: { name: RouteName; label: string; icon: string }[] = [
  { name: 'dashboard', label: 'Главная', icon: 'home' },
  { name: 'income', label: 'Доходы', icon: 'coins' },
  { name: 'expenses', label: 'Расходы', icon: 'receipt' },
  { name: 'savings', label: 'Накопления', icon: 'archive' },
  { name: 'analytics', label: 'Аналитика', icon: 'script' },
  { name: 'templates', label: 'Шаблоны', icon: 'copy' },
  { name: 'hero', label: 'Герой', icon: 'sword' },
  { name: 'assistant', label: 'Помощник', icon: 'robot' },
  { name: 'family', label: 'Семья', icon: 'users' },
  { name: 'admin', label: 'Управление', icon: 'server' },
]

function useNav() {
  const { user } = useSession()
  return user.is_admin ? NAV : NAV.filter((n) => n.name !== 'admin')
}

const MOBILE_MAIN = new Set<RouteName>(['dashboard', 'income', 'savings', 'hero'])

export function Layout({ route, children }: { route: RouteName; children: ReactNode }) {
  return (
    <div className="min-h-screen md:grid md:grid-cols-[15rem_1fr]">
      <Sidebar route={route} />
      <div className="flex min-w-0 flex-col">
        <TopBar />
        <main className="mx-auto w-full max-w-6xl flex-1 px-3 pt-4 pb-28 sm:px-6 md:pb-10">{children}</main>
      </div>
      <BottomNav route={route} />
      <Toasts />
    </div>
  )
}

function Logo({ compact = false }: { compact?: boolean }) {
  return (
    <a href={href('dashboard')} className="flex shrink-0 items-center gap-2 font-pixel text-2xl font-bold tracking-wide text-gold" aria-label="XPense — на главную">
      <Icon name="coins" size={26} />
      <span className={compact ? 'hidden min-[420px]:inline' : ''}>XPense</span>
    </a>
  )
}

function Sidebar({ route }: { route: RouteName }) {
  const nav = useNav()
  return (
    <aside className="sticky top-0 hidden h-screen flex-col gap-6 border-r-4 border-edge bg-bg-deep/60 p-4 md:flex">
      <div className="px-2 pt-1">
        <Logo />
      </div>
      <nav className="flex flex-col gap-1" aria-label="Основное меню">
        {nav.map((n) => {
          const active = n.name === route
          return (
            <a
              key={n.name}
              href={href(n.name)}
              aria-current={active ? 'page' : undefined}
              className={`flex items-center gap-3 px-3 py-2.5 font-pixel text-base transition-colors active:translate-y-[2px] ${
                active ? 'bg-panel-2 text-gold shadow-[inset_4px_0_0_var(--color-gold),inset_0_-3px_0_rgb(0_0_0/0.3)]' : 'text-muted hover:bg-panel hover:text-ink'
              }`}
            >
              <Icon name={n.icon} size={20} />
              {n.label}
              {active && <span className="ml-auto animate-blink">▸</span>}
            </a>
          )
        })}
      </nav>
      <p className="mt-auto px-2 text-[11px] leading-relaxed text-faint">У каждой монеты своя задача. Распределяйте зарплату, наполняйте сундуки, повышайте уровень.</p>
    </aside>
  )
}

const bottomTab = (active: boolean) =>
  `flex min-w-0 flex-col items-center gap-0.5 px-0.5 py-2 font-pixel text-[10px] leading-tight active:translate-y-[2px] ${active ? 'bg-panel-2 text-gold shadow-[inset_0_3px_0_var(--color-gold)]' : 'text-muted'}`

function BottomNav({ route }: { route: RouteName }) {
  const [more, setMore] = useState(false)
  const nav = useNav()
  const main = nav.filter((n) => MOBILE_MAIN.has(n.name))
  const rest = nav.filter((n) => !MOBILE_MAIN.has(n.name))
  const restActive = rest.some((n) => n.name === route)
  return (
    <>
      {more && (
        <div className="fixed inset-0 z-40 bg-black/50 md:hidden" onClick={() => setMore(false)}>
          <div className="panel animate-pop absolute inset-x-2 bottom-[calc(4.5rem+env(safe-area-inset-bottom))] grid grid-cols-2 gap-1 p-2" onClick={(e) => e.stopPropagation()}>
            {rest.map((n) => (
              <a key={n.name} href={href(n.name)} onClick={() => setMore(false)} className={`flex items-center gap-2 px-3 py-3 font-pixel text-sm ${n.name === route ? 'bg-panel-2 text-gold' : 'text-ink'}`}>
                <Icon name={n.icon} size={20} />
                {n.label}
              </a>
            ))}
          </div>
        </div>
      )}
      <nav className="fixed inset-x-0 bottom-0 z-40 border-t-4 border-edge bg-bg-deep pb-[env(safe-area-inset-bottom)] md:hidden" aria-label="Основное меню">
        <div className="grid grid-cols-5">
          {main.map((n) => (
            <a key={n.name} href={href(n.name)} aria-current={n.name === route ? 'page' : undefined} className={bottomTab(n.name === route)} onClick={() => setMore(false)}>
              <Icon name={n.icon} size={22} />
              <span className="max-w-full truncate">{n.label}</span>
            </a>
          ))}
          <button type="button" className={`${bottomTab(restActive || more)} cursor-pointer`} onClick={() => setMore((v) => !v)} aria-expanded={more}>
            <Icon name="bulletlist" size={22} />
            <span>Ещё</span>
          </button>
        </div>
      </nav>
    </>
  )
}

function TopBar() {
  const { summary, game } = useData()
  const { family } = useSession()
  const [settings, setSettings] = useState(false)
  const p = summary?.profile
  const span = p ? p.level_xp_next - p.level_xp_start : 1
  const progress = p ? Math.min(100, ((p.xp - p.level_xp_start) / span) * 100) : 0
  const blocks = 20
  const filled = Math.round((progress / 100) * blocks)

  return (
    <header className="sticky top-0 z-30 border-b-4 border-edge bg-bg/95 pt-[env(safe-area-inset-top)] backdrop-blur">
      <div className="mx-auto flex max-w-6xl min-w-0 items-center gap-2 px-3 py-2 sm:gap-3 sm:px-6">
        <div className="md:hidden">
          <Logo compact={!!family} />
        </div>
        <BudgetSwitch />
        <div className="ml-auto flex min-w-0 items-center gap-2 sm:gap-3">
          {summary && (
            <div className="hidden text-right lg:block">
              <div className="label !text-[11px]">Всего накоплено</div>
              <div className="money text-sm text-saved">{money(summary.savings_balance)}</div>
            </div>
          )}
          {game && (
            <a href={href("hero")} className="panel hidden items-center !bg-panel-2 px-2 py-1.5 hover:!bg-panel-3 sm:flex" title="Самоцветы — на сундуки с добычей">
              <Gems value={game.gems} className="text-sm" />
            </a>
          )}
          <a href={href('hero')} className="panel flex min-w-0 items-center gap-2 !bg-panel-2 py-1 pr-2 pl-1 hover:!bg-panel-3 sm:pr-3" title={p ? `${p.xp} XP — до ур. ${p.level + 1} осталось ${p.level_xp_next - p.xp} XP. 1 XP за каждые ${p.xp_unit} ед. валюты, отложенные в накопления.` : ''}>
            <div className="bg-bg-deep p-0.5">
              <Hero skin={game?.equipped.skin} size={32} />
            </div>
            <div className="flex w-14 flex-col gap-1 min-[380px]:w-20 sm:w-36">
              <div className="flex items-baseline justify-between gap-1 font-pixel leading-none">
                <span className="text-sm font-bold whitespace-nowrap text-gold">Ур. {p?.level ?? 1}</span>
                <span className="hidden truncate text-[10px] text-muted sm:inline">{equippedTitle(game)}</span>
              </div>
              <div className="relative flex gap-[1px] overflow-hidden bg-bg-deep p-[2px]" role="progressbar" aria-label="Опыт" aria-valuenow={Math.round(progress)} aria-valuemin={0} aria-valuemax={100}>
                {Array.from({ length: blocks }, (_, i) => (
                  <span key={i} className="h-1.5 flex-1" style={{ background: i < filled ? (i % 2 ? '#7c6cf0' : '#9d8ffa') : '#2a2a40' }} />
                ))}
                {filled > 0 && <span className="xp-shine pointer-events-none absolute inset-0" />}
              </div>
            </div>
          </a>
          <button type="button" onClick={() => setSettings(true)} className="flex h-10 w-10 shrink-0 cursor-pointer items-center justify-center text-muted hover:text-ink active:translate-y-[2px]" aria-label="Настройки" title="Настройки">
            <Icon name="settings-cog" size={22} />
          </button>
        </div>
      </div>
      {settings && <SettingsModal onClose={() => setSettings(false)} />}
    </header>
  )
}

export function BudgetSwitch({ className = '' }: { className?: string }) {
  const { family, budget, switchBudget } = useSession()
  if (!family) return null
  const options = [
    { value: 'personal' as const, label: 'Моё', icon: 'user', title: 'Личный бюджет' },
    { value: 'family' as const, label: 'Семья', icon: 'users', title: `Общий бюджет семьи «${family.name}»` },
  ]
  return (
    <div className={`panel-inset flex shrink-0 gap-0.5 p-0.5 ${className}`} role="radiogroup" aria-label="Бюджет">
      {options.map((o) => {
        const active = budget === o.value
        return (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={active}
            title={o.title}
            onClick={() => switchBudget(o.value)}
            className={`flex h-8 cursor-pointer items-center gap-1.5 px-2 font-pixel text-xs active:translate-y-[1px] sm:px-2.5 sm:text-sm ${active ? 'bg-gold text-[#1b1408]' : 'text-muted hover:text-ink'}`}
          >
            <Icon name={o.icon} size={16} />
            <span>{o.label}</span>
          </button>
        )
      })}
    </div>
  )
}

function SettingsModal({ onClose }: { onClose: () => void }) {
  const { settings, summary, mutate, toast } = useData()
  const session = useSession()
  const [name, setName] = useState(session.user.name)
  const [loginMethods, setLoginMethods] = useState(false)
  const inFamily = session.budget === 'family' && session.family
  const saved = settings.currency ?? 'RUB'
  const all = useMemo(() => allCurrencies(), [])
  const [currency, setCurrency] = useState(saved)
  const [custom, setCustom] = useState(!all.includes(saved))
  const [xpAuto, setXpAuto] = useState(!settings.xp_unit)
  const [xpUnit, setXpUnit] = useState(settings.xp_unit || String(summary?.profile.xp_unit ?? 1))
  const [error, setError] = useState<string | null>(null)
  const [font, setFont] = useState<'clean' | 'pixel'>(document.documentElement.dataset.font === 'pixel' ? 'pixel' : 'clean')

  const applyFont = (f: 'clean' | 'pixel') => {
    setFont(f)
    if (f === 'pixel') document.documentElement.dataset.font = 'pixel'
    else delete document.documentElement.dataset.font
    try {
      localStorage.setItem('xpense-font', f)
    } catch {
      return
    }
  }

  const code = currency.trim().toUpperCase()
  const autoUnit = code === saved ? (summary?.profile.xp_unit_auto ?? 1) : null
  const others = all.filter((c) => !POPULAR_CURRENCIES.includes(c))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!isCurrencyCode(code)) return setError('Код валюты — три латинские буквы, например USD')
    const unit = xpAuto ? '' : xpUnit.trim()
    if (unit && !/^[1-9]\d{0,6}$/.test(unit)) return setError('Курс XP — целое число от 1 до 1 000 000')
    if (name.trim() !== session.user.name) {
      try {
        session.setStatus(await api.updateMe(name))
      } catch (err) {
        toast(errorMessage(err), 'error')
        return
      }
    }
    if (await mutate(() => api.updateSettings({ currency: code, xp_unit: unit }), 'Настройки сохранены')) onClose()
  }

  if (loginMethods) return <LoginMethodsModal onClose={() => setLoginMethods(false)} />

  return (
    <Modal
      open
      onClose={onClose}
      title="Настройки"
      icon="settings-cog"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="gold" icon="check" type="submit" form="settings-form">
            Сохранить
          </Button>
        </>
      }
    >
      <form id="settings-form" onSubmit={submit} className="flex flex-col gap-5">
        <FormError message={error} />
        <Field label="Ваше имя" hint={`Вход по номеру ${session.user.phone}${session.user.is_admin ? ' · администратор' : ''}`}>
          {(id) => <input id={id} className="pixel-input" value={name} onChange={(e) => setName(e.target.value)} maxLength={40} placeholder={personName(session.user)} required />}
        </Field>
        <Button icon="key" onClick={() => setLoginMethods(true)}>
          Пароль и аутентификатор
        </Button>
        {inFamily && <p className="panel-inset p-2 text-xs text-muted">Валюта и курс опыта ниже — для общего бюджета семьи «{session.family?.name}».</p>}
        <Field label="Валюта" hint={<>Пример: <span className="money text-ink">{isCurrencyCode(code) ? currencySample(code) : '—'}</span>. Суммы не пересчитываются — меняется только отображение.</>}>
          {(id) => (
            <div className="flex flex-col gap-2">
              <select
                id={id}
                className="pixel-input"
                value={custom ? '__custom' : code}
                onChange={(e) => {
                  setError(null)
                  if (e.target.value === '__custom') {
                    setCustom(true)
                    return
                  }
                  setCustom(false)
                  setCurrency(e.target.value)
                }}
              >
                <optgroup label="Популярные">
                  {POPULAR_CURRENCIES.map((c) => (
                    <option key={c} value={c}>
                      {c} — {currencyName(c)}
                    </option>
                  ))}
                </optgroup>
                <optgroup label="Все валюты">
                  {others.map((c) => (
                    <option key={c} value={c}>
                      {c} — {currencyName(c)}
                    </option>
                  ))}
                </optgroup>
                <option value="__custom">Другая — ввести код…</option>
              </select>
              {custom && (
                <input
                  className="pixel-input money uppercase sm:max-w-40"
                  value={currency}
                  onChange={(e) => setCurrency(e.target.value.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 3))}
                  placeholder="XXX"
                  aria-label="Код валюты"
                  autoFocus
                />
              )}
            </div>
          )}
        </Field>

        <Field label="Курс опыта" hint={<>Уровень <i>L</i> начинается со 100 × (L − 1)² XP: ур. 2 = 100 XP, ур. 3 = 400 XP, ур. 4 = 900 XP.</>}>
          {(id) => (
            <div className="flex flex-col gap-2">
              <Toggle
                value={xpAuto ? 'auto' : 'own'}
                onChange={(v) => setXpAuto(v === 'auto')}
                options={[
                  { value: 'auto', label: 'Под валюту' },
                  { value: 'own', label: 'Свой' },
                ]}
              />
              {xpAuto ? (
                <p className="text-xs text-muted">{autoUnit ? `1 XP за каждые ${autoUnit.toLocaleString('ru-RU')} ${code} в долгосрочных накоплениях (≈ 1 доллар).` : 'Подберётся под валюту после сохранения: 1 XP ≈ 1 доллар.'}</p>
              ) : (
                <label htmlFor={id} className="flex flex-wrap items-center gap-2 text-sm">
                  1 XP за каждые
                  <input id={id} className="pixel-input money !w-32" inputMode="numeric" value={xpUnit} onChange={(e) => setXpUnit(e.target.value.replace(/\D/g, ''))} />
                  {isCurrencyCode(code) ? code : ''}
                </label>
              )}
            </div>
          )}
        </Field>

        <Field label="Шрифт заголовков" hint="Применяется сразу и запоминается на этом устройстве.">
          {() => (
            <Toggle
              value={font}
              onChange={applyFont}
              options={[
                { value: 'clean', label: 'Читаемый' },
                { value: 'pixel', label: 'Пиксельный' },
              ]}
            />
          )}
        </Field>

        <DataSection onClose={onClose} />
      </form>
    </Modal>
  )
}

function Toasts() {
  const { toasts, dismissToast } = useData()
  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-24 z-[60] flex flex-col items-center gap-2 px-3 md:bottom-6" aria-live="polite">
      {toasts.map((t) => {
        const style = {
          info: 'text-ink',
          success: 'text-remain',
          error: 'text-danger',
          level: 'text-gold',
          reward: 'text-reserve',
        }[t.tone]
        const icon = { info: 'info-box', success: 'check', error: 'warning-diamond', level: 'trophy', reward: 'diamond-gem' }[t.tone]
        return (
          <button
            key={t.id}
            type="button"
            onClick={() => dismissToast(t.id)}
            className={`panel animate-pop pointer-events-auto flex max-w-md cursor-pointer items-center gap-2 !bg-panel-2 px-4 py-2.5 text-left text-sm ${style} ${t.tone === 'level' || t.tone === 'reward' ? 'font-pixel text-base' : ''}`}
          >
            <Icon name={icon} size={18} />
            {t.message}
          </button>
        )
      })}
    </div>
  )
}

function DataSection({ onClose }: { onClose: () => void }) {
  const { refresh, toast } = useData()
  const { family } = useSession()
  const fileRef = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)

  const doImport = async () => {
    if (!file) return
    setBusy(true)
    try {
      await api.importBackup(file)
      await refresh()
      toast('База загружена', 'success')
      onClose()
    } catch (e) {
      toast(errorMessage(e), 'error')
    } finally {
      setBusy(false)
      setFile(null)
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <span className="label">Данные</span>
      <div className="grid gap-2 sm:grid-cols-2">
        <a href={backupUrl()} download className="pixel-btn h-10 w-full px-4 text-base">
          <Icon name="download" size={20} />
          Выгрузить базу
        </a>
        <Button icon="upload" className="w-full" onClick={() => fileRef.current?.click()} disabled={busy}>
          Загрузить базу
        </Button>
      </div>
      <input
        ref={fileRef}
        type="file"
        accept=".db,.sqlite,application/vnd.sqlite3,application/octet-stream"
        className="hidden"
        onChange={(e) => {
          setFile(e.target.files?.[0] ?? null)
          e.target.value = ''
        }}
      />
      <p className="text-[11px] leading-relaxed text-faint">
        {family ? 'Выгружается и заменяется текущий бюджет — личный или семейный, смотря что выбрано сверху. ' : ''}«Выгрузить» скачивает файл со всеми доходами, целями, шаблонами и прогрессом героя. «Загрузить» заменяет данные бюджета содержимым файла. Аккаунт и ключ ИИ в файл не попадают.
      </p>
      <div className="mt-2 flex items-center justify-between gap-3 border-t-2 border-edge pt-3">
        <span className="text-xs text-faint">Выход завершит сессию на этом устройстве.</span>
        <Button
          variant="ghost"
          size="sm"
          icon="logout"
          onClick={async () => {
            await api.logout().catch(() => undefined)
            window.location.reload()
          }}
        >
          Выйти
        </Button>
      </div>
      <ConfirmModal
        open={!!file}
        title="Заменить все данные?"
        message={file && `Все доходы, цели, шаблоны и прогресс ${family ? 'текущего бюджета' : 'бюджета'} заменятся содержимым «${file.name}». Вход и настройки ИИ останутся. Отменить это нельзя — при необходимости сначала выгрузите текущую базу.`}
        confirmLabel="Заменить"
        onClose={() => setFile(null)}
        onConfirm={doImport}
      />
    </div>
  )
}
