import { Icon, PICKER_ICONS } from './Icon'

export const SWATCHES = [
  '#f2735a', '#f97316', '#f59e0b', '#facc15', '#a3e635', '#4ade80', '#3ed598', '#2dd4bf',
  '#38bdf8', '#60a5fa', '#818cf8', '#8b7cf6', '#c084fc', '#f472b6', '#fb7185', '#94a3b8',
]

export function IconPicker({ value, color, onChange }: { value: string; color: string; onChange: (v: string) => void }) {
  return (
    <div className="panel-inset grid max-h-40 grid-cols-8 gap-1 overflow-y-auto p-2 sm:grid-cols-10" role="radiogroup" aria-label="Иконка">
      {PICKER_ICONS.map((name) => (
        <button
          key={name}
          type="button"
          role="radio"
          aria-checked={value === name}
          aria-label={name}
          title={name}
          onClick={() => onChange(name)}
          className={`flex aspect-square cursor-pointer items-center justify-center hover:bg-panel-3 ${value === name ? 'bg-panel-3 outline-2 outline-gold' : ''}`}
          style={{ color: value === name ? color : undefined }}
        >
          <Icon name={name} size={20} />
        </button>
      ))}
    </div>
  )
}

export function ColorPicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <div className="flex flex-wrap items-center gap-1.5" role="radiogroup" aria-label="Цвет">
      {SWATCHES.map((c) => (
        <button
          key={c}
          type="button"
          role="radio"
          aria-checked={value === c}
          aria-label={c}
          onClick={() => onChange(c)}
          className={`h-7 w-7 cursor-pointer ${value === c ? 'outline-2 outline-offset-2 outline-ink' : ''}`}
          style={{ background: c, boxShadow: 'inset 0 -3px 0 rgb(0 0 0 / 0.3)' }}
        />
      ))}
      <label className="relative flex h-7 cursor-pointer items-center gap-1 px-2 text-xs text-muted hover:text-ink" title="Свой цвет">
        <input type="color" value={value} onChange={(e) => onChange(e.target.value)} className="h-5 w-5 cursor-pointer border-0 bg-transparent p-0" />
        свой
      </label>
    </div>
  )
}
