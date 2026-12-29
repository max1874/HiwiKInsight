import { useState } from 'react'
import clsx from 'clsx'
import { Check, Pin, SlidersHorizontal } from 'lucide-react'
import type { AppMeta } from '../api'
import { paletteSlots } from '../data'
import { fmtInt } from '../format'
import { t, usePrefs } from '../prefs'
import { ActivityDialog, ActivitySearch, matchesApp } from './ActivityDialog'
import { AppIcon } from './AppIcon'
import { EmptyState } from './ui'

type Options = {
  activity: { app: AppMeta; current: number }[]
  selected: string[] | null
  defaults: string[]
  onApply: (keys: string[] | null) => void
}

export function ActivityComparison(options: Options) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button type="button" aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(true)}
        className="press inline-flex min-h-8 items-center gap-1 rounded-sm px-1 text-small font-medium text-primary hover:bg-primary-soft">
        <SlidersHorizontal className="hidden sm:block" size={15} aria-hidden />
        {t('对比 App', 'Compare')}
      </button>
      {open && <ComparisonPicker {...options} onClose={() => setOpen(false)} />}
    </>
  )
}

function ComparisonPicker({ activity, selected, defaults, onApply, onClose }: Options & { onClose: () => void }) {
  const { pinnedApps } = usePrefs()
  const [query, setQuery] = useState('')
  const [draft, setDraft] = useState(selected)
  const keys = draft ?? defaults
  const matches = activity.filter(({ app }) => matchesApp(app, query))
  const max = Math.min(activity.length, paletteSlots.length)
  return (
    <ActivityDialog title={t('选择对比 App', 'Choose apps to compare')} onClose={onClose}
      footer={<div className="flex items-center justify-between gap-2">
        <button type="button" className="press min-h-10 text-small font-medium text-primary disabled:text-text-3"
          disabled={!draft} onClick={() => { setDraft(null); setQuery('') }}>
          {t('恢复默认', 'Reset to default')}
        </button>
        <button type="button" disabled={!keys.length}
          onClick={() => { onApply(draft); onClose() }}
          className="press min-h-10 rounded-full bg-primary px-6 text-body font-semibold text-on-primary disabled:opacity-40">
          {t('完成', 'Done')}
        </button>
      </div>}>
      <div className="px-4 pb-2 sm:px-5">
        <div className="sticky top-0 z-10 bg-surface">
          {activity.length > 10 && <ActivitySearch query={query} onChange={setQuery} count={matches.length} total={activity.length} />}
          <div className="flex min-h-8 items-center justify-between gap-2 pb-1 text-small">
            <span role="status" className="num text-text-2">
              {t(`已选 ${keys.length} 款，最多 ${max} 款`, `${keys.length} selected, up to ${max}`)}
            </span>
            <button type="button" disabled={!keys.length} className="press min-h-8 font-medium text-primary disabled:text-text-3"
              onClick={() => setDraft([])}>{t('清空', 'Clear')}</button>
          </div>
        </div>
        {matches.map(({ app, current }) => {
          const checked = keys.includes(app.key)
          return (
            <button key={app.key} type="button" role="checkbox" aria-label={app.name} aria-checked={checked}
              disabled={!checked && keys.length >= max}
              onClick={() => setDraft(checked ? keys.filter((k) => k !== app.key) : [...keys, app.key])}
              className="flex min-h-12 w-full scroll-mt-24 items-center gap-2.5 border-t border-border text-left enabled:hover:bg-fill disabled:opacity-50">
              <AppIcon app={app} />
              <span className="min-w-0 truncate font-medium">{app.name}</span>
              {pinnedApps.includes(app.bundle) && <Pin size={12} aria-label={t('已置顶', 'Pinned')} fill="currentColor" className="shrink-0 text-primary" />}
              <span className="num ml-auto text-small text-text-2">{fmtInt(current)}</span>
              <span aria-hidden className={clsx('flex size-5 shrink-0 items-center justify-center rounded-full',
                checked ? 'bg-primary text-on-primary' : 'border border-border-strong')}>
                {checked && <Check size={14} strokeWidth={3} />}
              </span>
            </button>
          )
        })}
        {!matches.length && <EmptyState title={t('没有匹配的 App', 'No matching apps')} />}
      </div>
    </ActivityDialog>
  )
}
