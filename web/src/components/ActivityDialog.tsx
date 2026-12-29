import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'
import { CircleX, Search, X } from 'lucide-react'
import clsx from 'clsx'
import type { AppMeta } from '../api'
import { t } from '../prefs'

export function ActivityDialog({ title, onClose, children, footer, wide }: {
  title: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  wide?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const heading = useId()
  useLayoutEffect(() => {
    const dialog = ref.current!
    const root = document.documentElement
    const overflow = root.style.overflow
    root.style.overflow = 'hidden'
    dialog.showModal()
    // Keep the search box under the pointer as filtering changes the result count.
    dialog.style.height = dialog.offsetHeight + 'px'
    return () => {
      dialog.close()
      dialog.style.height = ''
      root.style.overflow = overflow
    }
  }, [])
  return (
    <dialog ref={ref} aria-labelledby={heading}
      className={clsx('pop-in m-auto max-h-[85dvh] w-[calc(100%-2rem)] overflow-hidden rounded-card bg-surface text-text shadow-pop backdrop:bg-[var(--scrim)] open:flex open:flex-col',
        wide ? 'max-w-lg' : 'max-w-sm')}
      onCancel={(e) => { e.preventDefault(); onClose() }}
      onClick={(e) => {
        if (e.target !== e.currentTarget) return
        const r = e.currentTarget.getBoundingClientRect()
        if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) onClose()
      }}>
      <header className="flex shrink-0 items-center justify-between gap-2 px-4 pt-4 pb-3 sm:px-5">
        <h2 id={heading} className="text-heading">{title}</h2>
        <button type="button" className="press flex size-8 shrink-0 items-center justify-center rounded-full bg-fill text-text-2 hover:bg-fill-strong"
          aria-label={t('关闭', 'Close')} onClick={onClose}>
          <X size={16} aria-hidden />
        </button>
      </header>
      <div className="scroll-thin min-h-0 flex-auto overflow-y-auto overscroll-contain">{children}</div>
      {footer && <footer className="shrink-0 border-t border-border px-4 py-3 sm:px-5">{footer}</footer>}
    </dialog>
  )
}

export function matchesApp(app: AppMeta, query: string) {
  const term = query.trim().toLowerCase()
  return !term || [app.name, app.key, app.bundle].some((s) => s.toLowerCase().includes(term))
}

export function ActivitySearch({ query, onChange, count, total }: {
  query: string; onChange: (value: string) => void; count: number; total: number
}) {
  const input = useRef<HTMLInputElement>(null)
  return (
    <div className="col-span-full mb-3 flex h-11 items-center gap-2 rounded-sm border border-transparent bg-fill pl-3 text-caption text-text-3 focus-within:border-primary">
      <Search size={17} className="shrink-0" aria-hidden />
      <input ref={input} role="searchbox" aria-label={t('搜索 App', 'Search apps')} placeholder={t('搜索 App', 'Search apps')}
        autoComplete="off" spellCheck={false} value={query} onChange={(e) => onChange(e.target.value)}
        className="h-full min-w-0 flex-1 bg-transparent text-base font-normal text-text placeholder:text-text-3 sm:text-body" />
      <span role="status" className={clsx('text-text-2', !query && 'pr-3')}>{count} / {total}</span>
      {query && (
        <button type="button" aria-label={t('清空搜索', 'Clear search')} onClick={() => { onChange(''); input.current?.focus() }}
          className="press -ml-2 flex size-11 items-center justify-center rounded-full text-text-2 hover:text-text">
          <CircleX size={17} aria-hidden />
        </button>
      )}
    </div>
  )
}
