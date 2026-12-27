export type Kind = 'expense' | 'savings'
export type TxKind = 'deposit' | 'withdrawal'

export interface Category {
  id: number
  name: string
  icon: string
  color: string
  created_at: string
}

export interface Allocation {
  id: number
  income_id: number
  income_title: string
  income_date: string
  kind: Kind
  title: string
  amount: number
  category_id: number | null
  category_name: string | null
  category_icon: string | null
  category_color: string | null
  savings_goal_id: number | null
  savings_goal_name: string | null
  note: string
  paid: boolean
  group_name: string
  created_at: string
}

export interface Income {
  id: number
  title: string
  amount: number
  topup: number
  date: string
  note: string
  spent: number
  planned: number
  saved: number
  reserved: number
  remaining: number
  created_at: string
  allocations: Allocation[]
}

export type GoalKind = 'long' | 'short'

export interface SavingsGoal {
  id: number
  name: string
  icon: string
  color: string
  target: number
  note: string
  kind: GoalKind
  due_date: string
  archived: boolean
  balance: number
  deposited: number
  withdrawn: number
  created_at: string
}

export interface SavingsTransaction {
  id: number
  goal_id: number
  goal_name: string
  kind: TxKind
  amount: number
  date: string
  note: string
  allocation_id: number | null
  income_id: number | null
  income_title: string | null
  created_at: string
  transfer: boolean
}

export interface TemplateItem {
  id?: number
  kind: Kind
  title: string
  amount: number
  category_id: number | null
  savings_goal_id: number | null
  group_name: string
  fill_rest: boolean
}

export interface Template {
  id: number
  name: string
  items: TemplateItem[]
  total: number
  created_at: string
}

export interface Totals {
  received: number
  topup: number
  spent: number
  planned: number
  saved: number
  reserved: number
  remaining: number
}

export interface Profile {
  level: number
  xp: number
  level_xp_start: number
  level_xp_next: number
  xp_unit: number
  xp_unit_auto: number
}

export interface Summary {
  profile: Profile
  all_time: Totals
  this_month: Totals
  savings_balance: number
  savings_target: number
  reserve_balance: number
  income_count: number
}

export interface CategorySlice {
  category_id: number | null
  name: string
  icon: string
  color: string
  amount: number
}

export interface GrowthPoint {
  date: string
  balance: number
}

export interface IncomeComparison {
  income_id: number
  title: string
  date: string
  amount: number
  spent: number
  planned: number
  saved: number
  reserved: number
  remaining: number
  savings_rate: number
}

export interface Analytics {
  mode: 'income' | 'range'
  from?: string
  to?: string
  income?: Income
  breakdown: Totals
  by_category: CategorySlice[]
  savings_growth: GrowthPoint[]
  comparison: IncomeComparison[]
  deposits: number
  withdrawals: number
}

export interface AllocationInput {
  kind: Kind
  title: string
  amount: number
  category_id: number | null
  savings_goal_id: number | null
  note: string
  paid: boolean
  group_name: string
  take_from_id?: number
}

export interface IncomeInput {
  title: string
  amount: number
  date: string
  note: string
}

export interface SavingsGoalInput {
  name: string
  icon: string
  color: string
  target: number
  note: string
  kind: GoalKind
  due_date: string
  archived: boolean
  initial_balance?: number
}

export interface CategoryInput {
  name: string
  icon: string
  color: string
}

export interface TemplateInput {
  name: string
  items: Omit<TemplateItem, 'id'>[]
}

export type Settings = Record<string, string>

export interface User {
  id: number
  name: string
  phone: string
  is_admin: boolean
  created_at: string
  has_password: boolean
  has_totp: boolean
}

export type IdentityProof = { password: string } | { code: string }

export interface FamilyMember {
  id: number
  name: string
  phone: string
  role: 'owner' | 'member'
  joined_at: string
}

export interface Family {
  id: number
  name: string
  role: 'owner' | 'member'
  members: FamilyMember[]
}

export interface FamilyResponse {
  family: Family | null
}

export interface AuthStatus {
  setup_required: boolean
  authenticated: boolean
  setup_token_required: boolean
  phone?: string
  user?: User
  family: Family | null
}

export interface InviteInfo {
  kind: 'register' | 'family' | 'reset'
  family_name: string
  user_name: string
  invited_by: string
  expires_at: string
}

export interface InviteLink {
  token: string
  expires_at: string
}

export interface AdminUser extends User {
  family_name: string
  active: boolean
}

export interface SetupStart {
  pending_id: string
  phone: string
  secret: string
  uri: string
  qr: string
}

export type Rarity = 'common' | 'rare' | 'epic' | 'legendary'
export type Slot = 'skin' | 'theme' | 'title'

export interface GameItem {
  id: string
  slot: Slot
  name: string
  rarity: Rarity
  default?: boolean
}

export interface GoalProgress {
  id: string
  name: string
  desc: string
  icon: string
  reward: number
  target: number
  progress: number
  done: boolean
  done_at?: string
}

export interface Reward {
  name: string
  amount: number
  kind: 'achievement' | 'quest' | 'welcome'
  icon: string
}

export interface GameState {
  gems: number
  chest_price: number
  chests_opened: number
  period: string
  achievements: GoalProgress[]
  quests: GoalProgress[]
  catalog: GameItem[]
  inventory: { item_id: string; count: number }[]
  equipped: Record<Slot, string>
  duplicate_refunds: Record<Rarity, number>
  drop_chances: Record<Rarity, number>
  history: { amount: number; reason: string; created_at: string }[]
  new_rewards: Reward[]
}

export interface ChestResult {
  item: GameItem
  duplicate: boolean
  refund: number
  gems: number
}

export interface AIConfig {
  base_url: string
  model: string
  system_prompt: string
  default_system_prompt: string
  custom_prompt: boolean
  has_key: boolean
  key_hint: string
}

export interface AIToolCall {
  id: string
  type: string
  function: { name: string; arguments: string }
}

export interface AIChat {
  id: number
  title: string
  updated_at: string
  busy: boolean
}

export interface AIMessage {
  id: number
  chat_id: number
  role: 'user' | 'assistant' | 'tool'
  content: string
  tool_calls: string
  tool_call_id: string
  author: string
  created_at: string
}

export interface AppVersion {
  sha: string
  date: string
  subject: string
}

export interface UpdateStatus {
  enabled: boolean
  pending: boolean
  state: 'idle' | 'checking' | 'updating' | 'failed'
  message: string
  checked_at: string
  current: AppVersion
  latest: AppVersion
  behind: number
  changes: string[]
}
