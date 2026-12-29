import { useState } from 'react'
import { Link } from 'react-router'
import clsx from 'clsx'
import { ChevronRight, Pin } from 'lucide-react'
import type { AppMeta } from '../api'
import { fmtInt } from '../format'
import { t, usePrefs } from '../prefs'
import { ActivityDialog, ActivitySearch, matchesApp } from './ActivityDialog'
import { AppIcon } from './AppIcon'
import { Card, DeltaBadge, EmptyState } from './ui'

type Ranking = {
  activity: { app: AppMeta; current: number; previous: number }[]
  timeline: { days: string[] | null; current: string; previous: string; detailRange: string }
}

const previewSize = 7

export function ActivityRanking({ activity, timeline, groups }: Ranking & {
  groups: { key: string; label: string; color: string; total: number }[]
}) {
  const [open, setOpen] = useState(false)
  const active = activity.filter((a) => a.current > 0).length
  const total = activity.reduce((n, a) => n + a.current, 0)
  return (
    <Card title={t('各 App 活跃', 'Active users by app')}
      actions={activity.length > previewSize && (
        <button type="button" aria-haspopup="dialog" onClick={() => setOpen(true)}
          className="press -my-2 -mr-1 inline-flex h-11 items-center gap-0.5 rounded-sm px-1 text-small font-medium text-primary hover:bg-primary-soft">
          {t('查看全部', 'View all')}<ChevronRight size={14} aria-hidden />
        </button>
      )}>
      <div className="num mb-2 flex justify-between text-small text-text-2">
        <span>{t(`${activity.length} 款中有 ${active} 款活跃`, `${active} of ${activity.length} apps active`)}</span>
        <span>{t('合计 ', 'Total ') + fmtInt(total) + t(' 人', '')}</span>
      </div>
      <div className="mb-4 flex h-2 gap-0.5 overflow-hidden rounded-full bg-fill">
        {groups.map(({ key, label, color, total }) => (
          <span key={key} title={label + ' · ' + fmtInt(total)} style={{ flex: total, backgroundColor: color }} />
        ))}
      </div>
      <RankingList activity={activity.slice(0, previewSize)} timeline={timeline} />
      {open && (
        <ActivityDialog title={t('各 App 活跃', 'Active users by app')} wide onClose={() => setOpen(false)}>
          <RankingList activity={activity} timeline={timeline} expanded />
        </ActivityDialog>
      )}
    </Card>
  )
}

function RankingList({ activity, timeline, expanded }: Ranking & { expanded?: boolean }) {
  const { pinnedApps } = usePrefs()
  const [query, setQuery] = useState('')
  const matches = activity.filter(({ app }) => matchesApp(app, query))
  const previousLabel = timeline.days ? timeline.previous : t('昨日同期', 'Yesterday')
  return (
    <div className={clsx('num grid grid-cols-[minmax(0,1fr)_auto_auto_auto] items-center gap-x-2.5 text-right text-small max-[375px]:gap-x-1.5 sm:gap-x-4',
      expanded && 'px-4 pb-3 sm:px-5')}>
      <div className={clsx('col-span-full grid grid-cols-subgrid items-center bg-surface pb-2 text-caption font-medium text-text-3', expanded && 'sticky top-0 z-10')}>
        {expanded && (
          <ActivitySearch query={query} onChange={setQuery} count={matches.length} total={activity.length} />
        )}
        <span className="text-left">App</span>
        <span title={previousLabel}>
          <span className="max-[375px]:hidden">{t(previousLabel, timeline.days ? 'Prior' : 'Yesterday')}</span>
          <span className="min-[375px]:hidden">{timeline.days ? t('上期', 'Prior') : t('昨日', 'Prev.')}</span>
        </span>
        <span title={timeline.current}>
          <span className="max-[375px]:hidden">{t(timeline.current, timeline.days ? 'Current' : 'Today')}</span>
          <span className="min-[375px]:hidden">{timeline.days ? t('本期', 'Now') : t('今日', 'Today')}</span>
        </span>
        <span>{t('增减', 'Change')}</span>
      </div>
      {matches.map(({ app, current, previous }) => (
        <Link key={app.key} to={'/overview?app=' + encodeURIComponent(app.key) + timeline.detailRange}
          className={clsx('col-span-full grid grid-cols-subgrid items-center border-t border-border hover:bg-fill focus-visible:bg-primary-soft active:bg-fill-strong',
            expanded ? 'min-h-12 scroll-mt-24' : 'h-11 sm:h-[42px]')}>
          <span className="flex min-w-0 items-center gap-2 text-left text-body font-medium text-text" title={app.name}>
            <AppIcon app={app} size={expanded ? 30 : 26} />
            <span className={expanded ? 'min-w-0 py-2 wrap-anywhere' : 'truncate'}>{app.name}</span>
            {pinnedApps.includes(app.bundle) && <Pin size={12} fill="currentColor" className="shrink-0 text-primary" aria-label={t('已置顶', 'Pinned')} />}
          </span>
          <span className="text-text-3"><span className="sr-only">{previousLabel} </span>{fmtInt(previous)}</span>
          <span className={current ? 'text-body font-semibold text-text' : 'text-text-3'}><span className="sr-only">{timeline.current} </span>{fmtInt(current)}</span>
          <span aria-hidden><DeltaBadge value={current - previous} format={fmtInt} /></span>
          <span className="sr-only">{t('增减 ', 'Change ') + fmtInt(current - previous)}</span>
        </Link>
      ))}
      {!matches.length && query.trim() && <EmptyState className="col-span-full" title={t('没有匹配的 App', 'No matching apps')} />}
    </div>
  )
}
