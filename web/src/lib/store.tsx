import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, ApiError } from '../api'
import type { Category, GameState, Income, SavingsGoal, Settings, Summary, Template } from '../types'
import { applyTheme } from './game'
import { setCurrency } from './format'

export type ToastTone = 'info' | 'success' | 'error' | 'level' | 'reward'
export interface Toast {
  id: number
  tone: ToastTone
  message: string
}

interface DataState {
  incomes: Income[]
  goals: SavingsGoal[]
  templates: Template[]
  categories: Category[]
  summary: Summary | null
  game: GameState | null
  setGame: (g: GameState) => void
  settings: Settings
  loading: boolean
  loadError: string | null
  version: number
  refresh: () => Promise<void>
  toasts: Toast[]
  toast: (message: string, tone?: ToastTone) => void
  dismissToast: (id: number) => void
  mutate: (fn: () => Promise<unknown>, success?: string) => Promise<boolean>
}

const DataContext = createContext<DataState | null>(null)

export function errorMessage(e: unknown) {
  if (e instanceof ApiError) return e.message
  if (e instanceof Error) return e.message
  return 'Что-то пошло не так'
}

export function DataProvider({ children }: { children: ReactNode }) {
  const [incomes, setIncomes] = useState<Income[]>([])
  const [goals, setGoals] = useState<SavingsGoal[]>([])
  const [templates, setTemplates] = useState<Template[]>([])
  const [categories, setCategories] = useState<Category[]>([])
  const [summary, setSummary] = useState<Summary | null>(null)
  const [game, setGameState] = useState<GameState | null>(null)
  const [settings, setSettings] = useState<Settings>({ currency: 'USD' })
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [version, setVersion] = useState(0)
  const [toasts, setToasts] = useState<Toast[]>([])
  const toastId = useRef(0)
  const lastLevel = useRef<number | null>(null)

  const dismissToast = useCallback((id: number) => setToasts((t) => t.filter((x) => x.id !== id)), [])
  const toast = useCallback(
    (message: string, tone: ToastTone = 'info') => {
      const id = ++toastId.current
      setToasts((t) => [...t.slice(-3), { id, tone, message }])
      window.setTimeout(() => dismissToast(id), tone === 'error' ? 6000 : tone === 'reward' ? 5000 : 3500)
    },
    [dismissToast],
  )

  const refresh = useCallback(async () => {
    try {
      const [inc, g, t, c, s, st, gm] = await Promise.all([
        api.incomes(),
        api.goals(),
        api.templates(),
        api.categories(),
        api.summary(),
        api.settings(),
        api.game().catch(() => null),
      ])
      if (gm) {
        setGameState(gm)
        applyTheme(gm.equipped.theme)
        for (const r of gm.new_rewards) {
          const what = r.kind === 'achievement' ? 'Достижение' : r.kind === 'quest' ? 'Задание выполнено' : 'Награда'
          toast(`${what}: «${r.name}» +${r.amount} самоцветов`, 'reward')
        }
      }
      setCurrency(st.currency || 'USD')
      setIncomes(inc)
      setGoals(g)
      setTemplates(t)
      setCategories(c)
      setSettings(st)
      setSummary(s)
      setLoadError(null)
      setVersion((v) => v + 1)
      if (lastLevel.current !== null && s.profile.level > lastLevel.current) {
        toast(`НОВЫЙ УРОВЕНЬ! Вы достигли ур. ${s.profile.level}`, 'level')
      }
      lastLevel.current = s.profile.level
    } catch (e) {
      setLoadError(errorMessage(e))
    } finally {
      setLoading(false)
    }
  }, [toast])

  useEffect(() => {
    refresh()
  }, [refresh])

  const mutate = useCallback(
    async (fn: () => Promise<unknown>, success?: string) => {
      try {
        await fn()
        await refresh()
        if (success) toast(success, 'success')
        return true
      } catch (e) {
        toast(errorMessage(e), 'error')
        return false
      }
    },
    [refresh, toast],
  )

  const setGame = useCallback((g: GameState) => {
    setGameState(g)
    applyTheme(g.equipped.theme)
  }, [])

  const value = useMemo(
    () => ({ incomes, goals, templates, categories, summary, game, setGame, settings, loading, loadError, version, refresh, toasts, toast, dismissToast, mutate }),
    [incomes, goals, templates, categories, summary, game, setGame, settings, loading, loadError, version, refresh, toasts, toast, dismissToast, mutate],
  )
  return <DataContext.Provider value={value}>{children}</DataContext.Provider>
}

export function useData() {
  const ctx = useContext(DataContext)
  if (!ctx) throw new Error('useData must be used inside DataProvider')
  return ctx
}
