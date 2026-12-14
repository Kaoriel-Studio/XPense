import { createContext, useContext } from 'react'
import type { BudgetKind } from '../api'
import type { AuthStatus, Family, User } from '../types'

export interface Session {
  user: User
  family: Family | null
  budget: BudgetKind
  switchBudget: (b: BudgetKind) => void
  setStatus: (s: AuthStatus) => void
  reload: () => Promise<void>
}

export const SessionContext = createContext<Session | null>(null)

export function useSession() {
  const ctx = useContext(SessionContext)
  if (!ctx) throw new Error('useSession must be used inside AuthGate')
  return ctx
}

export const personName = (p: { name: string; phone: string }) => p.name || `Участник …${p.phone.slice(-4)}`

export function readInviteToken() {
  const m = window.location.hash.match(/^#\/?invite\/([A-Za-z0-9_-]{16,})/)
  return m ? m[1] : null
}

export function clearInviteFromUrl() {
  window.history.replaceState(null, '', `${window.location.pathname}${window.location.search}#/`)
  window.dispatchEvent(new HashChangeEvent('hashchange'))
}
