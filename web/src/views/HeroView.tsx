import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { api } from '../api'
import type { ChestResult, GameItem, GoalProgress, Slot } from '../types'
import { errorMessage, useData } from '../lib/store'
import { formatDate } from '../lib/format'
import { Hero, ItemPreview, RARITY, SLOT_LABEL, equippedTitle, owns } from '../lib/game'
import { Chest, Icon } from '../components/Icon'
import { Button, PageHeader, Panel, Spinner, Toggle } from '../components/ui'

export function Gems({ value, className = '' }: { value: number; className?: string }) {
  const [bump, setBump] = useState(false)
  const prev = useRef(value)
  useEffect(() => {
    if (value !== prev.current) {
      setBump(true)
      const t = window.setTimeout(() => setBump(false), 400)
      prev.current = value
      return () => window.clearTimeout(t)
    }
  }, [value])
  return (
    <span className={`inline-flex items-center gap-1 font-pixel font-bold text-reserve ${bump ? 'gem-bump' : ''} ${className}`} title="Самоцветы — тратятся на сундуки">
      <Icon name="diamond-gem" size={16} />
      {value.toLocaleString('ru-RU')}
    </span>
  )
}

export function ProgressRow({ g }: { g: GoalProgress }) {
  const pct = Math.min(100, (g.progress / Math.max(g.target, 1)) * 100)
  const blocks = 12
  const filled = Math.round((pct / 100) * blocks)
  return (
    <li className={`flex items-center gap-3 py-2 ${g.done ? '' : ''}`}>
      <span className={`grid size-9 shrink-0 place-items-center ${g.done ? 'bg-gold text-bg-deep' : 'bg-bg-deep text-muted'}`}>
        <Icon name={g.done ? 'check' : g.icon} size={20} />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline justify-between gap-2">
          <span className={`truncate text-sm font-semibold ${g.done ? 'text-gold' : ''}`}>{g.name}</span>
          <span className="shrink-0 text-[11px] text-reserve">+{g.reward}</span>
        </div>
        <div className="text-[11px] text-faint">{g.desc}</div>
        {!g.done && (
          <div className="mt-1 flex items-center gap-2">
            <div className="flex flex-1 gap-[1px] bg-bg-deep p-[2px]">
              {Array.from({ length: blocks }, (_, i) => (
                <span key={i} className="h-1.5 flex-1" style={{ background: i < filled ? '#38bdf8' : '#2a2a40' }} />
              ))}
            </div>
            <span className="text-[10px] text-muted">
              {g.progress}/{g.target}
            </span>
          </div>
        )}
      </div>
    </li>
  )
}

export function HeroView() {
  const { game, summary, setGame, refresh, toast } = useData()
  const [slot, setSlot] = useState<Slot>('skin')
  const [opening, setOpening] = useState(false)
  const [busy, setBusy] = useState<string | null>(null)

  if (!game) return <Spinner />
  const p = summary?.profile
  const span = p ? p.level_xp_next - p.level_xp_start : 1
  const xpPct = p ? Math.min(100, ((p.xp - p.level_xp_start) / span) * 100) : 0
  const unlocked = game.achievements.filter((a) => a.done).length
  const items = game.catalog.filter((i) => i.slot === slot)
  const ownedCount = game.catalog.filter((i) => !i.default && owns(game, i)).length
  const droppable = game.catalog.filter((i) => !i.default).length
  const questsDone = game.quests.filter((q) => q.done).length

  const equip = async (item: GameItem) => {
    setBusy(item.id)
    try {
      await api.equip(item.id)
      setGame({ ...game, equipped: { ...game.equipped, [item.slot]: item.id } })
      toast(`Надето: ${item.name}`, 'success')
    } catch (e) {
      toast(errorMessage(e), 'error')
    } finally {
      setBusy(null)
    }
  }

  return (
    <>
      <PageHeader title="Герой" subtitle="Выполняйте задания, получайте самоцветы, открывайте сундуки" icon="sword" />

      <div className="grid gap-4 lg:grid-cols-[1.1fr_1fr]">
        <Panel>
          <div className="flex flex-wrap items-center gap-5">
            <div className="grid size-36 shrink-0 place-items-center bg-bg-deep">
              <Hero skin={game.equipped.skin} size={112} />
            </div>
            <div className="flex min-w-0 flex-1 flex-col gap-2">
              <span className="title-banner self-start px-2 py-0.5 font-pixel text-sm text-gold">{equippedTitle(game)}</span>
              <div className="font-pixel text-3xl font-bold">Ур. {p?.level ?? 1}</div>
              <div>
                <div className="relative h-3 bg-bg-deep p-[2px]">
                  <div className="h-full bg-saved" style={{ width: `${xpPct}%` }} />
                </div>
                <div className="mt-1 text-[11px] text-muted">
                  {p ? `${p.xp - p.level_xp_start} / ${span} XP до ур. ${p.level + 1}` : ''} · XP дают долгосрочные накопления
                </div>
              </div>
              <div className="flex flex-wrap gap-3 text-sm">
                <Gems value={game.gems} className="text-lg" />
                <span className="text-muted">
                  <Icon name="trophy" size={14} className="inline text-gold" /> {unlocked}/{game.achievements.length}
                </span>
                <span className="text-muted">
                  <Icon name="sword" size={14} className="inline" /> {ownedCount}/{droppable} предметов
                </span>
              </div>
            </div>
          </div>
        </Panel>

        <Panel>
          <div className="flex items-center gap-4">
            <button type="button" className="chest-idle shrink-0 cursor-pointer" onClick={() => setOpening(true)} aria-label="Открыть сундук">
              <Chest size={96} />
            </button>
            <div className="flex min-w-0 flex-1 flex-col gap-2">
              <h2 className="font-pixel text-lg font-semibold">Сундук с добычей</h2>
              <p className="text-xs text-muted">Облики героя, темы оформления и титулы. Повторный предмет возвращает часть самоцветов.</p>
              <div className="flex flex-wrap gap-x-3 text-[11px]">
                {(['common', 'rare', 'epic', 'legendary'] as const).map((r) => (
                  <span key={r} style={{ color: RARITY[r].color }}>
                    {RARITY[r].label} {game.drop_chances?.[r]}%
                  </span>
                ))}
              </div>
              <Button variant="gold" icon="diamond-gem" onClick={() => setOpening(true)} disabled={game.gems < game.chest_price}>
                Открыть за {game.chest_price}
              </Button>
              {game.gems < game.chest_price && <p className="text-[11px] text-faint">Не хватает {game.chest_price - game.gems} самоцветов — выполните задание месяца.</p>}
            </div>
          </div>
        </Panel>
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-2">
        <Panel title={`Задания месяца · ${questsDone}/${game.quests.length}`} icon={<Icon name="script" className="text-gold" />}>
          <p className="-mt-1 mb-1 text-[11px] text-faint">Обновляются 1-го числа. Награда приходит сама, как только условие выполнено.</p>
          <ul className="flex flex-col divide-y-2 divide-edge">
            {game.quests.map((q) => (
              <ProgressRow key={q.id} g={q} />
            ))}
          </ul>
        </Panel>

        <Panel title="Гардероб" icon={<Icon name="shirt" className="text-gold" />}>
          <Toggle value={slot} onChange={setSlot} options={(['skin', 'theme', 'title'] as const).map((s) => ({ value: s, label: SLOT_LABEL[s] }))} />
          <ul className="mt-3 grid grid-cols-3 gap-2 sm:grid-cols-4">
            {items.map((it) => {
              const have = owns(game, it)
              const on = game.equipped[it.slot] === it.id
              const color = RARITY[it.rarity].color
              return (
                <li key={it.id}>
                  <button
                    type="button"
                    disabled={!have || on || busy === it.id}
                    onClick={() => equip(it)}
                    className={`flex w-full flex-col items-center gap-1 p-2 text-center transition ${have ? 'cursor-pointer hover:bg-panel-3' : 'cursor-default'} ${on ? 'bg-panel-3' : 'bg-bg-deep'}`}
                    style={{ boxShadow: `inset 0 0 0 2px ${on ? 'var(--color-gold)' : have ? color + '80' : 'transparent'}` }}
                    title={have ? (on ? 'Надето' : 'Надеть') : `Ещё не найдено · ${RARITY[it.rarity].label}`}
                  >
                    <div className={have ? '' : 'opacity-25 grayscale'}>
                      <ItemPreview item={it} size={48} />
                    </div>
                    <span className={`line-clamp-2 text-[11px] leading-tight ${have ? 'text-ink' : 'text-faint'}`}>{have ? it.name : '???'}</span>
                    <span className="text-[9px] uppercase" style={{ color }}>
                      {on ? 'надето' : RARITY[it.rarity].label}
                    </span>
                  </button>
                </li>
              )
            })}
          </ul>
        </Panel>
      </div>

      <Panel title={`Достижения · ${unlocked}/${game.achievements.length}`} icon={<Icon name="trophy" className="text-gold" />} className="mt-4">
        <ul className="grid gap-x-6 sm:grid-cols-2">
          {[...game.achievements]
            .toSorted((a, b) => Number(b.done) - Number(a.done))
            .map((a) => (
              <ProgressRow key={a.id} g={a} />
            ))}
        </ul>
      </Panel>

      {game.history.length > 0 && (
        <Panel title="Журнал самоцветов" icon={<Icon name="diamond-gem" className="text-reserve" />} className="mt-4">
          <ul className="flex flex-col divide-y-2 divide-edge text-sm">
            {game.history.map((h, i) => (
              <li key={i} className="flex items-center gap-3 py-1.5">
                <span className="w-24 shrink-0 text-[11px] text-faint">{formatDate(h.created_at.slice(0, 10))}</span>
                <span className="min-w-0 flex-1 truncate">{h.reason}</span>
                <span className={`money ${h.amount > 0 ? 'text-remain' : 'text-spent'}`}>
                  {h.amount > 0 ? '+' : ''}
                  {h.amount}
                </span>
              </li>
            ))}
          </ul>
        </Panel>
      )}

      {opening && <ChestModal onClose={() => setOpening(false)} onDone={refresh} onEquip={equip} />}
    </>
  )
}

type Phase = 'ready' | 'spinning' | 'reveal'

const RARITY_ORDER = ['legendary', 'epic', 'rare', 'common'] as const
const CARD = 112
const GAP = 8
const STEP = CARD + GAP
const STRIP = 58
const WIN_AT = 50
const SPIN_MS = 6500

let audio: AudioContext | null = null
const soundOn = () => localStorage.getItem('xpense-sound') !== 'off'
function blip(freq: number, dur = 0.035, vol = 0.05, type: OscillatorType = 'square', at = 0) {
  if (!soundOn()) return
  try {
    audio ??= new AudioContext()
    const t = audio.currentTime + at
    const o = audio.createOscillator()
    const g = audio.createGain()
    o.type = type
    o.frequency.value = freq
    g.gain.setValueAtTime(vol, t)
    g.gain.exponentialRampToValueAtTime(0.0001, t + dur)
    o.connect(g).connect(audio.destination)
    o.start(t)
    o.stop(t + dur)
  } catch {
  }
}
const FANFARE: Record<string, number[]> = {
  common: [523, 659],
  rare: [523, 659, 784],
  epic: [523, 659, 784, 1047],
  legendary: [523, 659, 784, 1047, 1319, 1568],
}
const fanfare = (r: string) => FANFARE[r].forEach((f, i) => blip(f, 0.18, 0.06, 'triangle', i * 0.09))

function randomItem(pool: GameItem[], chances: Record<string, number>): GameItem {
  let x = Math.random() * 100
  let rarity: string = 'common'
  for (const r of RARITY_ORDER) {
    x -= chances[r] ?? 0
    if (x < 0) {
      rarity = r
      break
    }
  }
  const of = pool.filter((i) => i.rarity === rarity)
  const from = of.length ? of : pool
  return from[Math.floor(Math.random() * from.length)]
}

function buildStrip(pool: GameItem[], chances: Record<string, number>, prize: GameItem) {
  const strip = Array.from({ length: STRIP }, () => randomItem(pool, chances))
  strip[WIN_AT] = prize
  if (prize.rarity !== 'legendary' && Math.random() < 0.5) {
    const shiny = pool.filter((i) => i.rarity === 'legendary')
    if (shiny.length) strip[WIN_AT + (Math.random() < 0.5 ? 1 : -1)] = shiny[Math.floor(Math.random() * shiny.length)]
  }
  return strip
}

function RollCard({ item, state = '', owned, small }: { item: GameItem; state?: '' | 'win' | 'dim'; owned?: boolean; small?: boolean }) {
  const r = RARITY[item.rarity]
  const w = small ? 88 : CARD
  return (
    <div
      className={`relative flex shrink-0 flex-col items-center overflow-hidden pt-2 transition-opacity duration-700 ${state === 'dim' ? 'opacity-25' : ''} ${state === 'win' ? 'rarity-glow' : ''}`}
      style={{
        width: w,
        height: small ? 108 : 136,
        ['--glow' as string]: r.color,
        background: `linear-gradient(to top, ${r.color}40, transparent 65%), var(--color-bg-deep)`,
        boxShadow: `inset 0 0 0 2px ${state === 'win' ? r.color : r.color + '50'}`,
      }}
    >
      <div className={`grid w-full place-items-center ${small ? 'h-[58px]' : 'h-[78px]'}`}>
        <ItemPreview item={item} size={small ? 48 : 64} />
      </div>
      <span className="line-clamp-2 px-1.5 text-center text-[11px] leading-tight">{item.name}</span>
      {owned && (
        <span className="absolute top-1 right-1 text-remain" title="Уже есть">
          <Icon name="check" size={14} />
        </span>
      )}
      <span className="absolute inset-x-0 bottom-0 h-1.5" style={{ background: r.color }} />
    </div>
  )
}

function ChestModal({ onClose, onDone, onEquip }: { onClose: () => void; onDone: () => Promise<void>; onEquip: (i: GameItem) => Promise<void> }) {
  const { game, toast } = useData()
  const [phase, setPhase] = useState<Phase>('ready')
  const [result, setResult] = useState<ChestResult | null>(null)
  const [strip, setStrip] = useState<GameItem[]>([])
  const [spinId, setSpinId] = useState(0)
  const [offset, setOffset] = useState(0)
  const [duration, setDuration] = useState(SPIN_MS)
  const [error, setError] = useState<string | null>(null)
  const [sound, setSound] = useState(soundOn())
  const viewRef = useRef<HTMLDivElement>(null)
  const tapeRef = useRef<HTMLDivElement>(null)
  const markerRef = useRef<HTMLDivElement>(null)
  const target = useRef(0)
  const frame = useRef(0)
  const timers = useRef<number[]>([])

  const pool = (game?.catalog ?? []).filter((i) => !i.default)
  const chances = game?.drop_chances ?? { common: 60, rare: 28, epic: 10, legendary: 2 }
  const gems = game?.gems ?? 0
  const price = game?.chest_price ?? 100
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && phase !== 'spinning' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [phase, onClose])
  useEffect(
    () => () => {
      timers.current.forEach(window.clearTimeout)
      cancelAnimationFrame(frame.current)
    },
    [],
  )

  const finish = (res: ChestResult) => {
    cancelAnimationFrame(frame.current)
    setPhase('reveal')
    fanfare(res.item.rarity)
    onDone()
  }

  const watchTicks = () => {
    let last = -1
    const loop = () => {
      const view = viewRef.current
      const tape = tapeRef.current
      if (!view || !tape) return
      const center = view.getBoundingClientRect().left + view.clientWidth / 2 - tape.getBoundingClientRect().left
      const idx = Math.floor(center / STEP)
      if (idx !== last) {
        if (last !== -1) {
          blip(1500, 0.025, 0.035)
          const m = markerRef.current
          if (m) {
            m.classList.remove('marker-tick')
            void m.offsetWidth
            m.classList.add('marker-tick')
          }
        }
        last = idx
      }
      frame.current = requestAnimationFrame(loop)
    }
    frame.current = requestAnimationFrame(loop)
  }

  const open = async () => {
    if (gems < price && phase === 'ready') return
    setError(null)
    let res: ChestResult
    try {
      res = await api.openChest()
    } catch (e) {
      setError(errorMessage(e))
      return
    }
    try {
      audio ??= new AudioContext()
    } catch {
    }
    const ms = reduced ? 1200 : SPIN_MS
    const jitter = (Math.random() - 0.5) * (CARD - 24)
    setResult(res)
    setStrip(buildStrip(pool, chances, res.item))
    setSpinId((n) => n + 1)
    setDuration(0)
    setOffset(0)
    setPhase('spinning')
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        const viewW = viewRef.current?.clientWidth ?? 600
        target.current = WIN_AT * STEP + CARD / 2 - viewW / 2 + jitter
        setDuration(ms)
        setOffset(target.current)
        watchTicks()
        timers.current.push(window.setTimeout(() => finish(res), ms + 150))
      }),
    )
  }

  const skip = () => {
    if (phase !== 'spinning' || !result) return
    timers.current.forEach(window.clearTimeout)
    setDuration(250)
    setOffset(target.current + 0.01)
    timers.current.push(window.setTimeout(() => finish(result), 300))
  }

  const toggleSound = () => {
    localStorage.setItem('xpense-sound', sound ? 'off' : 'on')
    setSound(!sound)
  }

  const rarity = result ? RARITY[result.item.rarity] : RARITY.common
  const showTape = phase !== 'ready'

  return createPortal(
    <div className="fixed inset-0 z-[70] flex overflow-y-auto overscroll-contain bg-bg-deep/[0.97] px-3 pt-[max(0.75rem,env(safe-area-inset-top))] pb-[max(0.75rem,env(safe-area-inset-bottom))]" role="dialog" aria-modal="true" aria-label="Открытие сундука">
      <div className="relative m-auto flex w-full max-w-3xl flex-col items-center gap-4 py-6 text-center" style={{ ['--glow' as string]: rarity.color }}>
        <div className="flex w-full items-center justify-between gap-2">
          <span className="flex items-center gap-2 font-pixel text-lg">
            <Chest size={32} /> Сундук с добычей
          </span>
          <span className="flex items-center gap-3">
            <Gems value={gems} />
            <button type="button" onClick={toggleSound} className="text-muted hover:text-ink" title={sound ? 'Выключить звук' : 'Включить звук'} aria-label={sound ? 'Выключить звук' : 'Включить звук'}>
              <Icon name={sound ? 'volume-3' : 'volume-x'} size={20} />
            </button>
          </span>
        </div>

        {showTape ? (
          <div ref={viewRef} className="relative w-full overflow-hidden border-y-4 border-edge bg-bg-deep py-3" onClick={skip}>
            <div
              key={spinId}
              ref={tapeRef}
              className="flex will-change-transform"
              style={{ gap: GAP, transform: `translateX(${-offset}px)`, transition: duration ? `transform ${duration}ms cubic-bezier(0.08, 0.6, 0.12, 1)` : 'none' }}
            >
              {strip.map((it, i) => (
                <RollCard key={i} item={it} state={phase === 'reveal' ? (i === WIN_AT ? 'win' : 'dim') : ''} />
              ))}
            </div>
            <div className="pointer-events-none absolute inset-y-0 left-0 w-16 bg-gradient-to-r from-black/80 to-transparent" />
            <div className="pointer-events-none absolute inset-y-0 right-0 w-16 bg-gradient-to-l from-black/80 to-transparent" />
            <div ref={markerRef} className="pointer-events-none absolute inset-y-0 left-1/2 -ml-[2px] w-1 bg-gold shadow-[0_0_12px_var(--color-gold)]">
              <span className="absolute -top-0.5 left-1/2 -ml-[7px] border-x-[7px] border-t-[9px] border-x-transparent border-t-gold" />
              <span className="absolute -bottom-0.5 left-1/2 -ml-[7px] border-x-[7px] border-b-[9px] border-x-transparent border-b-gold" />
            </div>
          </div>
        ) : (
          <div className="chest-idle py-2">
            <Chest size={120} />
          </div>
        )}

        <div className="min-h-[76px]">
          {phase === 'reveal' && result ? (
            <div className="chest-reveal flex flex-col items-center gap-1">
              <span className="font-pixel text-xs tracking-widest uppercase" style={{ color: rarity.color }}>
                {rarity.label} · {SLOT_LABEL[result.item.slot]}
              </span>
              <span className="font-pixel text-2xl font-bold">{result.item.name}</span>
              {result.duplicate ? (
                <span className="text-sm text-muted">
                  Уже есть — возвращено <span className="text-reserve">+{result.refund}</span> самоцветов
                </span>
              ) : (
                <span className="text-sm text-remain">Новый предмет!</span>
              )}
            </div>
          ) : phase === 'spinning' ? (
            <span className="font-pixel text-lg text-gold">Крутим… <span className="text-xs text-faint">(нажмите на ленту, чтобы пропустить)</span></span>
          ) : (
            <span className="text-sm text-muted">Цена — {price} самоцветов. Лента остановится на одном из предметов ниже.</span>
          )}
        </div>

        {error && <p className="text-sm text-danger">{error}</p>}

        <div className="flex flex-wrap justify-center gap-2">
          {phase === 'ready' && (
            <>
              <Button variant="ghost" onClick={onClose}>
                Закрыть
              </Button>
              <Button variant="gold" icon="diamond-gem" onClick={open} disabled={gems < price}>
                Открыть за {price}
              </Button>
            </>
          )}
          {phase === 'reveal' && result && (
            <>
              {!result.duplicate && (
                <Button
                  variant="purple"
                  icon="check"
                  onClick={async () => {
                    await onEquip(result.item)
                    onClose()
                  }}
                >
                  Надеть
                </Button>
              )}
              <Button
                variant="gold"
                icon="diamond-gem"
                onClick={() => {
                  if (gems < price) toast('Самоцветов не хватает на ещё один сундук', 'info')
                  else open()
                }}
              >
                Ещё ({price})
              </Button>
              <Button variant="ghost" onClick={onClose}>
                Готово
              </Button>
            </>
          )}
        </div>

        {phase === 'ready' && game && (
          <section className="mt-2 w-full text-left">
            <h3 className="mb-2 font-pixel text-sm text-muted">Что может выпасть</h3>
            <div className="flex flex-col gap-3">
              {RARITY_ORDER.map((r) => {
                const items = pool.filter((i) => i.rarity === r)
                if (!items.length) return null
                return (
                  <div key={r}>
                    <div className="mb-1.5 flex items-baseline gap-2 text-xs">
                      <span className="font-pixel font-semibold" style={{ color: RARITY[r].color }}>
                        {RARITY[r].label}
                      </span>
                      <span className="text-faint">
                        шанс {chances[r]}% · повтор вернёт {game.duplicate_refunds[r]}
                      </span>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      {items.map((it) => (
                        <RollCard key={it.id} item={it} owned={owns(game, it)} small />
                      ))}
                    </div>
                  </div>
                )
              })}
            </div>
          </section>
        )}
      </div>
    </div>,
    document.body,
  )
}
