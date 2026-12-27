import type {
  Allocation,
  AllocationInput,
  Analytics,
  Category,
  CategoryInput,
  Income,
  IncomeInput,
  SavingsGoal,
  SavingsGoalInput,
  SavingsTransaction,
  Settings,
  Summary,
  Template,
  TemplateInput,
  TxKind,
  AuthStatus,
  SetupStart,
  GameState,
  ChestResult,
  AIConfig,
  AIChat,
  AIMessage,
  UpdateStatus,
  FamilyResponse,
  InviteInfo,
  InviteLink,
  AdminUser,
  IdentityProof,
} from './types'

export const UNAUTHORIZED_EVENT = 'xpense:unauthorized'
export const BUDGET_LOST_EVENT = 'xpense:budget-lost'

export type BudgetKind = 'personal' | 'family'

const BUDGET_KEY = 'xpense-budget'

let budget: BudgetKind = (() => {
  try {
    return localStorage.getItem(BUDGET_KEY) === 'family' ? 'family' : 'personal'
  } catch {
    return 'personal'
  }
})()

export const currentBudget = () => budget

export function setBudget(next: BudgetKind) {
  budget = next
  try {
    localStorage.setItem(BUDGET_KEY, next)
  } catch {
  }
}

const budgetHeaders = (): Record<string, string> => (budget === 'family' ? { 'X-Budget': 'family' } : {})

export const backupUrl = () => (budget === 'family' ? '/api/backup?budget=family' : '/api/backup')

export const inviteUrl = (token: string) => `${window.location.origin}/#/invite/${token}`

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message)
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers: { ...budgetHeaders(), ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}) },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError('Сервер недоступен. Проверьте подключение.', 0)
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: unknown = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = null
  }
  if (res.status === 401 && !path.startsWith('/auth/')) window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
  if (res.status === 403 && (data as { code?: string } | null)?.code === 'no_family') {
    setBudget('personal')
    window.dispatchEvent(new Event(BUDGET_LOST_EVENT))
  }
  if (!res.ok) {
    const msg = (data as { error?: string } | null)?.error ?? `Ошибка запроса (${res.status})`
    throw new ApiError(msg.charAt(0).toUpperCase() + msg.slice(1), res.status)
  }
  return data as T
}

const qs = (params: Record<string, string | number | undefined | null>) => {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== '') p.set(k, String(v))
  const s = p.toString()
  return s ? `?${s}` : ''
}

export const api = {
  summary: () => request<Summary>('GET', '/summary'),
  settings: () => request<Settings>('GET', '/settings'),
  updateSettings: (s: Settings) => request<Settings>('PUT', '/settings', s),

  categories: () => request<Category[]>('GET', '/categories'),
  createCategory: (c: CategoryInput) => request<Category>('POST', '/categories', c),
  updateCategory: (id: number, c: CategoryInput) => request<Category>('PUT', `/categories/${id}`, c),
  deleteCategory: (id: number) => request<void>('DELETE', `/categories/${id}`),

  incomes: (from?: string, to?: string) => request<Income[]>('GET', `/incomes${qs({ from, to })}`),
  createIncome: (i: IncomeInput) => request<Income>('POST', '/incomes', i),
  updateIncome: (id: number, i: IncomeInput) => request<Income>('PUT', `/incomes/${id}`, i),
  deleteIncome: (id: number) => request<void>('DELETE', `/incomes/${id}`),

  createAllocation: (incomeId: number, a: AllocationInput) =>
    request<Allocation>('POST', `/incomes/${incomeId}/allocations`, a),
  createAllocations: (incomeId: number, items: AllocationInput[]) =>
    request<Allocation[]>('POST', `/incomes/${incomeId}/allocations/bulk`, { items }),
  allocations: (f: { kind?: string; paid?: number; category_id?: number | null; q?: string; from?: string; to?: string; limit?: number }) =>
    request<Allocation[]>('GET', `/allocations${qs(f)}`),
  updateAllocation: (id: number, a: AllocationInput) => request<Allocation>('PUT', `/allocations/${id}`, a),
  setPaid: (id: number, paid: boolean) => request<Allocation>('PUT', `/allocations/${id}/paid`, { paid }),
  deleteAllocation: (id: number) => request<void>('DELETE', `/allocations/${id}`),

  goals: () => request<SavingsGoal[]>('GET', '/savings/goals'),
  createGoal: (g: SavingsGoalInput) => request<SavingsGoal>('POST', '/savings/goals', g),
  updateGoal: (id: number, g: SavingsGoalInput) => request<SavingsGoal>('PUT', `/savings/goals/${id}`, g),
  deleteGoal: (id: number) => request<void>('DELETE', `/savings/goals/${id}`),
  goalTransactions: (id: number) => request<SavingsTransaction[]>('GET', `/savings/goals/${id}/transactions`),
  recentTransactions: (limit = 20) => request<SavingsTransaction[]>('GET', `/savings/transactions${qs({ limit })}`),
  createTransaction: (goalId: number, t: { kind: TxKind; amount: number; date: string; note: string }) =>
    request<SavingsTransaction>('POST', `/savings/goals/${goalId}/transactions`, t),
  transferSavings: (goalId: number, t: { to_goal_id: number; amount: number; date: string; note: string }) => request<void>('POST', `/savings/goals/${goalId}/transfer`, t),
  goalToIncome: (goalId: number, t: { envelope_id?: number; income_id?: number; new_envelope?: string; paid?: boolean; category_id?: number | null; amount: number; date: string; note: string }) =>
    request<{ income_id: number; envelope_id: number }>('POST', `/savings/goals/${goalId}/to-income`, t),
  updateTransaction: (id: number, t: { kind: TxKind; amount: number; date: string; note: string }) =>
    request<SavingsTransaction>('PUT', `/savings/transactions/${id}`, t),
  linkWithdrawal: (id: number, t: { income_id: number; title: string; category_id: number | null }) =>
    request<{ income_id: number; envelope_id: number }>('POST', `/savings/transactions/${id}/link`, t),
  deleteTransaction: (id: number) => request<void>('DELETE', `/savings/transactions/${id}`),

  templates: () => request<Template[]>('GET', '/templates'),
  createTemplate: (t: TemplateInput) => request<Template>('POST', '/templates', t),
  updateTemplate: (id: number, t: TemplateInput) => request<Template>('PUT', `/templates/${id}`, t),
  deleteTemplate: (id: number) => request<void>('DELETE', `/templates/${id}`),

  analytics: (p: { income_id?: number; from?: string; to?: string }) => request<Analytics>('GET', `/analytics${qs(p)}`),
  applyTemplate: (id: number, incomeId: number) => request<Allocation[]>('POST', `/templates/${id}/apply`, { income_id: incomeId }),

  authStatus: () => request<AuthStatus>('GET', '/auth/status'),
  setupStart: (p: { name: string; phone: string; setup_token?: string; invite?: string }) => request<SetupStart>('POST', '/auth/setup', p),
  register: (p: { name: string; phone: string; password: string; setup_token?: string; invite?: string }) => request<AuthStatus>('POST', '/auth/setup', p),
  changePassword: (new_password: string, proof: IdentityProof) => request<AuthStatus>('PUT', '/me/password', { new_password, ...proof }),
  totpStart: (proof: IdentityProof) => request<SetupStart>('POST', '/me/totp', proof),
  totpConfirm: (pending_id: string, code: string) => request<AuthStatus>('POST', '/me/totp/confirm', { pending_id, code }),
  totpDisable: (password: string) => request<AuthStatus>('DELETE', '/me/totp', { password }),
  inviteInfo: (token: string) => request<InviteInfo>('GET', `/auth/invite/${encodeURIComponent(token)}`),
  updateMe: (name: string) => request<AuthStatus>('PUT', '/me', { name }),

  family: () => request<FamilyResponse>('GET', '/family'),
  createFamily: (name: string) => request<FamilyResponse>('POST', '/family', { name }),
  renameFamily: (name: string) => request<FamilyResponse>('PUT', '/family', { name }),
  dissolveFamily: () => request<void>('DELETE', '/family'),
  joinFamily: (invite: string) => request<FamilyResponse>('POST', '/family/join', { invite }),
  leaveFamily: () => request<void>('POST', '/family/leave'),
  familyInvite: () => request<InviteLink>('POST', '/family/invite'),
  revokeFamilyInvite: () => request<void>('DELETE', '/family/invite'),
  removeMember: (id: number) => request<FamilyResponse>('DELETE', `/family/members/${id}`),

  adminUsers: () => request<AdminUser[]>('GET', '/admin/users'),
  adminInvite: () => request<InviteLink>('POST', '/admin/invites'),
  adminResetUser: (id: number) => request<InviteLink>('POST', `/admin/users/${id}/reset`),
  adminDeleteUser: (id: number) => request<void>('DELETE', `/admin/users/${id}`),
  setupConfirm: (pending_id: string, code: string) => request<AuthStatus>('POST', '/auth/setup/confirm', { pending_id, code }),
  login: (phone: string, secret: IdentityProof) => request<AuthStatus>('POST', '/auth/login', { phone, ...secret }),
  logout: () => request<void>('POST', '/auth/logout'),

  game: () => request<GameState>('GET', '/game'),
  openChest: () => request<ChestResult>('POST', '/game/chest'),
  equip: (item_id: string) => request<void>('PUT', '/game/equip', { item_id }),

  aiConfig: () => request<AIConfig>('GET', '/ai/config'),
  saveAIConfig: (c: { base_url: string; model: string; system_prompt: string; api_key?: string }) => request<AIConfig>('PUT', '/ai/config', c),
  testAI: () => request<{ reply: string }>('POST', '/ai/test'),
  aiChats: () => request<AIChat[]>('GET', '/ai/chats'),
  aiMessages: (chatId: number) => request<AIMessage[]>('GET', `/ai/chats/${chatId}/messages`),
  createAIChat: (title: string) => request<{ id: number }>('POST', '/ai/chats', { title }),
  deleteAIChat: (chatId: number) => request<void>('DELETE', `/ai/chats/${chatId}`),
  aiChat: (chat_id: number, message: string) => request<{ chat_id: number; messages: AIMessage[]; changed: boolean }>('POST', '/ai/chat', { chat_id, message, tz: Intl.DateTimeFormat().resolvedOptions().timeZone }),

  updateStatus: () => request<UpdateStatus>('GET', '/admin/update'),
  checkUpdate: () => request<void>('POST', '/admin/update/check'),
  applyUpdate: () => request<void>('POST', '/admin/update/apply'),

  importBackup: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    let res: Response
    try {
      res = await fetch('/api/backup', { method: 'POST', body: fd, headers: budgetHeaders() })
    } catch {
      throw new ApiError('Сервер недоступен. Проверьте подключение.', 0)
    }
    if (!res.ok) {
      const data = (await res.json().catch(() => null)) as { error?: string } | null
      throw new ApiError(data?.error ?? `Ошибка загрузки (${res.status})`, res.status)
    }
  },
}
