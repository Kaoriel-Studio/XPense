import { useEffect, useId, useRef, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Icon } from './Icon'
import { money, pct } from '../lib/format'

type Variant = 'default' | 'gold' | 'green' | 'purple' | 'red' | 'ghost'
const VARIANTS: Record<Variant, string> = {
  default: '',
  gold: '[--btn:var(--color-gold)] [--btn-dark:var(--color-gold-dark)] [--btn-ink:#1b1408]',
  green: '[--btn:var(--color-remain)] [--btn-dark:var(--color-remain-dark)] [--btn-ink:#06281a]',
  purple: '[--btn:var(--color-saved)] [--btn-dark:var(--color-saved-dark)] [--btn-ink:#ffffff]',
  red: '[--btn:var(--color-danger)] [--btn-dark:var(--color-danger-dark)] [--btn-ink:#ffffff]',
  ghost: '[--btn:var(--color-panel-2)] [--btn-dark:var(--color-panel)] [--btn-ink:var(--color-muted)]',
}
const SIZES = { sm: 'h-8 px-2.5 text-sm', md: 'h-10 px-4 text-base', lg: 'h-12 px-5 text-lg' }

export function Button({
  variant = 'default',
  size = 'md',
  icon,
  className = '',
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: keyof typeof SIZES; icon?: string }) {
  return (
    <button type="button" className={`pixel-btn ${VARIANTS[variant]} ${SIZES[size]} ${className}`} {...rest}>
      {icon && <Icon name={icon} size={size === 'sm' ? 16 : 20} />}
      {children}
    </button>
  )
}

export function IconButton({ icon, label, className = '', ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { icon: string; label: string }) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      className={`inline-flex h-8 w-8 items-center justify-center text-muted hover:bg-panel-3 hover:text-ink active:translate-y-[2px] cursor-pointer ${className}`}
      {...rest}
    >
      <Icon name={icon} size={18} />
    </button>
  )
}

export function Panel({ title, icon, actions, className = '', children }: { title?: ReactNode; icon?: ReactNode; actions?: ReactNode; className?: string; children: ReactNode }) {
  return (
    <section className={`panel p-4 sm:p-5 ${className}`}>
      {(title || actions) && (
        <header className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <h2 className="flex items-center gap-2 text-lg font-semibold text-ink">
            {icon}
            {title}
          </h2>
          {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </header>
      )}
      {children}
    </section>
  )
}

export function PageHeader({ title, subtitle, icon, actions }: { title: string; subtitle?: string; icon: string; actions?: ReactNode }) {
  return (
    <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
      <div className="flex items-center gap-3">
        <div className="panel flex h-12 w-12 items-center justify-center !bg-panel-2 text-gold">
          <Icon name={icon} size={28} />
        </div>
        <div>
          <h1 className="text-2xl font-bold leading-tight sm:text-3xl">{title}</h1>
          {subtitle && <p className="text-xs text-muted sm:text-sm">{subtitle}</p>}
        </div>
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  )
}

export function StatTile({ label, value, tone = 'ink', icon, hint }: { label: string; value: number; tone?: 'ink' | 'spent' | 'planned' | 'reserve' | 'saved' | 'remain' | 'gold'; icon: string; hint?: string }) {
  const color = { ink: 'text-ink', spent: 'text-spent', planned: 'text-planned', reserve: 'text-reserve', saved: 'text-saved', remain: 'text-remain', gold: 'text-gold' }[tone]
  return (
    <div className="panel-inset flex min-w-0 flex-col gap-1 p-3">
      <span className="label flex items-center gap-1.5">
        <Icon name={icon} size={14} className={color} />
        {label}
      </span>
      <span className={`money truncate text-lg font-semibold sm:text-xl ${color}`}>{money(value)}</span>
      {hint && <span className="text-[11px] text-faint">{hint}</span>}
    </div>
  )
}

export function Empty({ icon, title, children }: { icon: string; title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-4 py-10 text-center">
      <div className="text-faint">
        <Icon name={icon} size={40} />
      </div>
      <p className="font-pixel text-lg text-muted">{title}</p>
      {children}
    </div>
  )
}

export function Badge({ color, icon, children }: { color?: string | null; icon?: string | null; children: ReactNode }) {
  return (
    <span
      className="inline-flex max-w-full min-w-0 shrink items-center gap-1 px-1.5 py-0.5 font-pixel text-[11px] leading-none"
      style={{ background: `${color ?? '#64748b'}26`, color: color ?? '#94a3b8', boxShadow: `inset 0 0 0 1px ${color ?? '#64748b'}66` }}
    >
      {icon && <Icon name={icon} size={12} />}
      <span className="truncate">{children}</span>
    </span>
  )
}

export interface Segment {
  value: number
  color: string
  label: string
}

export function SegmentBar({ segments, total, blocks = 24, height = 14, empty = '#2a2a40' }: { segments: Segment[]; total: number; blocks?: number; height?: number; empty?: string }) {
  const bounds: { end: number; color: string }[] = []
  let acc = 0
  for (const s of segments) {
    acc += pct(s.value, total)
    bounds.push({ end: acc, color: s.color })
  }
  const title = segments.map((s) => `${s.label}: ${money(s.value)} (${pct(s.value, total).toFixed(1)}%)`).join(' · ')
  return (
    <div className="panel-inset flex gap-[2px] p-[3px]" role="img" aria-label={title} title={title}>
      {Array.from({ length: blocks }, (_, i) => {
        const mid = ((i + 0.5) / blocks) * 100
        const seg = bounds.find((b) => mid <= b.end + 1e-9)
        const color = seg?.color ?? empty
        return (
          <div
            key={i}
            className="flex-1"
            style={{
              height,
              background: color,
              boxShadow: seg ? 'inset 0 -3px 0 rgb(0 0 0 / 0.28), inset 0 2px 0 rgb(255 255 255 / 0.25)' : 'inset 0 2px 0 rgb(0 0 0 / 0.3)',
            }}
          />
        )
      })}
    </div>
  )
}

export function Legend({ items, total }: { items: Segment[]; total: number }) {
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs">
      {items.map((s) => (
        <span key={s.label} className="flex items-center gap-1.5 text-muted">
          <span className="inline-block h-2.5 w-2.5" style={{ background: s.color }} />
          {s.label} <span className="text-ink">{pct(s.value, total).toFixed(0)}%</span>
        </span>
      ))}
    </div>
  )
}

export const COLORS = {
  spent: '#f2735a',
  planned: '#f5b342',
  reserve: '#38bdf8',
  saved: '#8b7cf6',
  remain: '#3ed598',
  gold: '#f8c35b',
}

const openModals: object[] = []
let pageOverflow = ''

export function Modal({ open, onClose, title, icon, children, footer, wide = false }: { open: boolean; onClose: () => void; title: string; icon?: string; children: ReactNode; footer?: ReactNode; wide?: boolean }) {
  const ref = useRef<HTMLDivElement>(null)
  const closeRef = useRef(onClose)
  useEffect(() => {
    closeRef.current = onClose
  })
  useEffect(() => {
    if (!open) return
    const token = {}
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && openModals.at(-1) === token && closeRef.current()
    window.addEventListener('keydown', onKey)
    if (openModals.length === 0) {
      pageOverflow = document.body.style.overflow
      document.body.style.overflow = 'hidden'
    }
    openModals.push(token)
    if (window.matchMedia('(pointer: fine)').matches) ref.current?.querySelector<HTMLElement>('input, select, textarea')?.focus()
    return () => {
      window.removeEventListener('keydown', onKey)
      openModals.splice(openModals.indexOf(token), 1)
      if (openModals.length === 0) document.body.style.overflow = pageOverflow
    }
  }, [open])
  if (!open) return null
  return createPortal(
    <div className="fixed inset-0 z-50 flex items-end justify-center overscroll-contain bg-black/70 px-2 pt-[max(0.5rem,env(safe-area-inset-top))] pb-[max(0.5rem,env(safe-area-inset-bottom))] sm:items-center sm:p-6" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div ref={ref} role="dialog" aria-modal="true" aria-label={title} className={`panel animate-pop flex max-h-[92dvh] w-full flex-col ${wide ? 'max-w-3xl' : 'max-w-lg'}`}>
        <header className="flex shrink-0 items-center justify-between gap-2 border-b-4 border-edge bg-panel-2 px-4 py-3">
          <h2 className="flex min-w-0 items-center gap-2 text-lg font-semibold">
            {icon && <Icon name={icon} size={20} className="shrink-0 text-gold" />}
            <span className="truncate">{title}</span>
          </h2>
          <IconButton icon="close" label="Закрыть" onClick={onClose} />
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4">{children}</div>
        {footer && <footer className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t-4 border-edge bg-panel-2 px-4 py-3 max-sm:[&>*]:flex-1">{footer}</footer>}
      </div>
    </div>,
    document.body,
  )
}

export function ConfirmModal({ open, title, message, confirmLabel = 'Удалить', onConfirm, onClose, busy }: { open: boolean; title: string; message: ReactNode; confirmLabel?: string; onConfirm: () => void; onClose: () => void; busy?: boolean }) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title={title}
      icon="warning-diamond"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button variant="red" icon="trash" onClick={onConfirm} disabled={busy}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <div className="text-sm leading-relaxed text-muted">{message}</div>
    </Modal>
  )
}

export function Field({ label, hint, error, children, className = '' }: { label: string; hint?: ReactNode; error?: string | null; children: (id: string) => ReactNode; className?: string }) {
  const id = useId()
  return (
    <div className={`flex flex-col gap-1.5 ${className}`}>
      <label htmlFor={id} className="label">
        {label}
      </label>
      {children(id)}
      {error ? <span className="text-xs text-danger">{error}</span> : hint ? <span className="text-xs text-faint">{hint}</span> : null}
    </div>
  )
}

export function FormError({ message }: { message: string | null }) {
  if (!message) return null
  return (
    <div className="panel-inset mb-3 flex items-start gap-2 p-3 text-sm text-danger" role="alert">
      <Icon name="warning-diamond" size={18} />
      <span>{message}</span>
    </div>
  )
}

export function Toggle<T extends string>({ value, options, onChange }: { value: T; options: { value: T; label: string; icon?: string }[]; onChange: (v: T) => void }) {
  return (
    <div className="panel-inset inline-flex max-w-full gap-1 overflow-x-auto overscroll-x-contain p-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden" role="radiogroup">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          onClick={() => onChange(o.value)}
          className={`flex shrink-0 cursor-pointer items-center gap-1.5 px-3 py-1.5 font-pixel text-sm whitespace-nowrap transition-colors active:translate-y-[1px] ${
            value === o.value ? 'bg-gold text-[#1b1408] shadow-[inset_0_-3px_0_var(--color-gold-dark)]' : 'text-muted hover:text-ink'
          }`}
        >
          {o.icon && <Icon name={o.icon} size={16} />}
          {o.label}
        </button>
      ))}
    </div>
  )
}

export function Spinner() {
  return (
    <div className="flex items-center justify-center gap-1 py-12" aria-label="Загрузка">
      {[0, 1, 2].map((i) => (
        <span key={i} className="h-3 w-3 animate-blink bg-gold" style={{ animationDelay: `${i * 0.2}s` }} />
      ))}
    </div>
  )
}
