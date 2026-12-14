import type { GameItem, GameState, Rarity, Slot } from '../types'
import { PixelSprite } from '../components/Icon'

export const RARITY: Record<Rarity, { label: string; color: string }> = {
  common: { label: 'Обычный', color: '#b4b2d0' },
  rare: { label: 'Редкий', color: '#38bdf8' },
  epic: { label: 'Эпический', color: '#b49bff' },
  legendary: { label: 'Легендарный', color: '#f8c35b' },
}

export const SLOT_LABEL: Record<Slot, string> = { skin: 'Облик', theme: 'Тема', title: 'Титул' }

const HERO = [
  '................',
  '.....######.....',
  '....#hhhhhh#....',
  '...#hhHHHHhh#...',
  '...#hssssssh#...',
  '...#s#ss#ss#....',
  '...#ssssssss#...',
  '....#ssmmss#....',
  '.....######.....',
  '....#cccccc#....',
  '...#cCCyyCCc#...',
  '..#scCCyyCCcs#..',
  '..#s#cccccc#s#..',
  '....#pp##pp#....',
  '....#kk#.#kk#...',
  '....###..###....',
]

const BASE: Record<string, string> = {
  '#': '#0b0b12',
  h: '#6b3e26',
  H: '#8d5636',
  s: '#f3c49b',
  m: '#c96a5a',
  c: '#3f7a5f',
  C: '#56a37f',
  y: '#f8c35b',
  p: '#3a3a63',
  k: '#5b3a22',
}

const HATS = {
  crown: ['....#.#..#.#....', '....#a#aa#a#....', '....#aaeeaa#....'],
  wizard: ['.......##.......', '......#aa#......', '.....#aaea#.....', '..#AAAAAAAAAA#..'],
  horns: ['.##..........##.', '.#a#.######.#a#.', '..#a#aaaaaa#a#..', '...#aaAAAAaa#...'],
  halo: ['.....aaaaaa.....'],
  plume: ['.......aa.......'],
  cap: ['................', '....########....', '...#aaaaaaaa#...', '..#AAAAAAAAAA#..'],
} as const

interface Skin {
  palette: Record<string, string>
  hat?: keyof typeof HATS
}

const SKINS: Record<string, Skin> = {
  skin_novice: { palette: {} },
  skin_knight: { palette: { h: '#8a8fa3', H: '#c2c6d4', c: '#6b7280', C: '#9ca3af', y: '#e5e7eb', p: '#4b5563', k: '#374151', a: '#ef4f5f' }, hat: 'plume' },
  skin_ranger: { palette: { h: '#2f5d3a', H: '#3f7d4e', c: '#4d7c3a', C: '#6b9e4f', y: '#a16207', p: '#5b4636', k: '#3f2d1f' } },
  skin_merchant: { palette: { h: '#3b2414', H: '#5b3a22', c: '#9f1239', C: '#be123c', y: '#f8c35b', p: '#3a2a1a', a: '#7c2d12', A: '#a16207' }, hat: 'cap' },
  skin_mage: { palette: { c: '#2846a8', C: '#3b5fd6', y: '#f8c35b', p: '#1e2f6e', k: '#1e2f6e', h: '#d6d3d1', H: '#f5f5f4', a: '#2846a8', A: '#1e2f6e', e: '#f8c35b' }, hat: 'wizard' },
  skin_rogue: { palette: { h: '#1f1b2e', H: '#2d2742', c: '#3b2f5a', C: '#4c3d75', y: '#a78bfa', p: '#1f1b2e', k: '#120f1c', m: '#2d2742' } },
  skin_viking: { palette: { h: '#c2410c', H: '#ea580c', c: '#78716c', C: '#a8a29e', y: '#ca8a04', p: '#57534e', k: '#44403c', a: '#e7e5e4', A: '#a8a29e' }, hat: 'horns' },
  skin_paladin: { palette: { h: '#fde68a', H: '#fef3c7', c: '#d1d5db', C: '#f9fafb', y: '#f8c35b', p: '#9ca3af', k: '#6b7280', a: '#ffe7a3' }, hat: 'halo' },
  skin_necro: { palette: { s: '#a7c4a0', h: '#111827', H: '#1f2937', c: '#14141f', C: '#262640', y: '#4ade80', p: '#0b0b12', k: '#0b0b12', m: '#4ade80' } },
  skin_dragon: { palette: { h: '#1c1917', H: '#44403c', c: '#991b1b', C: '#dc2626', y: '#fbbf24', p: '#450a0a', k: '#1c1917', a: '#fbbf24', A: '#b45309' }, hat: 'horns' },
  skin_king: { palette: { h: '#78350f', H: '#a16207', c: '#7e22ce', C: '#a855f7', y: '#fef08a', p: '#7c2d12', k: '#451a03', a: '#f8c35b', e: '#ef4f5f' }, hat: 'crown' },
}

function heroRows(hat?: keyof typeof HATS) {
  if (!hat) return HERO
  const top = HATS[hat]
  return HERO.map((row, y) => {
    const over = top[y]
    if (!over) return row
    return [...row].map((ch, x) => (over[x] === '.' ? ch : over[x])).join('')
  })
}

export function Hero({ skin = 'skin_novice', size = 40, animate = true, className = '' }: { skin?: string; size?: number; animate?: boolean; className?: string }) {
  const s = SKINS[skin] ?? SKINS.skin_novice
  return <PixelSprite rows={heroRows(s.hat)} palette={{ ...BASE, ...s.palette }} size={size} className={`${animate ? 'animate-float' : ''} ${className}`} />
}

export const THEMES: Record<string, string[]> = {
  theme_dungeon: ['#181825', '#11111b', '#232338', '#37375a'],
  theme_forest: ['#141f1a', '#0d1612', '#1d2b24', '#2f4439'],
  theme_ocean: ['#121b28', '#0b121c', '#1a2638', '#2a3c55'],
  theme_desert: ['#211b13', '#16120c', '#2d251a', '#463a29'],
  theme_volcano: ['#22131a', '#170c11', '#2f1a22', '#4a2834'],
  theme_space: ['#0f0e1f', '#07071a', '#18163a', '#2b275b'],
  theme_royal: ['#1e1910', '#14100a', '#2a2315', '#453921'],
}

export function applyTheme(id: string | undefined) {
  const name = id && id !== 'theme_dungeon' ? id.replace('theme_', '') : ''
  if (name) document.documentElement.dataset.theme = name
  else delete document.documentElement.dataset.theme
  try {
    localStorage.setItem('xpense-theme', name)
  } catch {
  }
}

export function itemById(game: GameState | null, id: string | undefined): GameItem | undefined {
  return game?.catalog.find((i) => i.id === id)
}

export function equippedTitle(game: GameState | null) {
  return itemById(game, game?.equipped.title)?.name ?? 'Новичок'
}

export function owns(game: GameState, item: GameItem) {
  return item.default || game.inventory.some((o) => o.item_id === item.id)
}

export function ItemPreview({ item, size = 64 }: { item: GameItem; size?: number }) {
  if (item.slot === 'skin') return <Hero skin={item.id} size={size} animate={false} />
  if (item.slot === 'theme') {
    const [bg, deep, panel, hi] = THEMES[item.id] ?? THEMES.theme_dungeon
    return (
      <div className="grid grid-cols-2 gap-0.5 border-2 border-edge p-0.5" style={{ width: size, height: size, background: deep }}>
        <span style={{ background: bg }} />
        <span style={{ background: panel }} />
        <span style={{ background: hi }} />
        <span style={{ background: RARITY[item.rarity].color }} />
      </div>
    )
  }
  return (
    <div className="grid place-items-center" style={{ width: size, height: size }}>
      <span className={`title-banner px-2 py-1 text-center font-pixel leading-tight ${size >= 80 ? 'text-base' : 'text-[11px]'}`} style={{ color: RARITY[item.rarity].color }}>
        {item.name}
      </span>
    </div>
  )
}
