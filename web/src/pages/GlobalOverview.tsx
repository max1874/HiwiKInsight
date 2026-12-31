import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router'
import clsx from 'clsx'
import { CirclePlus } from 'lucide-react'
import { api, ApiError, num, rows, type AppMeta, type MetricResult } from '../api'
import { paletteSlots, slotColor, useFilters, useMeta } from '../data'
import { addDays, delta, fmtAxisDay, fmtInt, fmtLongDay, fmtWeekday } from '../format'
import { pinRank, t, useAppOrder, usePrefs } from '../prefs'
import { ActivityComparison } from '../components/ActivityComparison'
import { ActivityRanking } from '../components/ActivityRanking'
import { AppleApps } from '../components/AppleApps'
import { TrendChart } from '../components/Chart'
import { DateRangeControl, globalItem, Page } from '../components/Layout'
import { Card, DeltaBadge, EmptyState, KpiCard, QueryState, Segmented } from '../components/ui'

type ActivityPoint = {
  current: number | null
  previous: number
  cumulative_current: number | null
  cumulative_previous: number
}
type AppActivity = {
  app: AppMeta
  current: number
  previous: number
  points: ActivityPoint[]
}
type Timeline = {
  days: string[] | null
  hour: number
  asOf: string
  current: string
  previous: string
  detailRange: string
}

const clock = (h: number) => String(h).padStart(2, '0') + ':00'
const range = (h: number) => clock(h) + '–' + clock(h + 1)
const hours = Array.from({ length: 24 }, (_, h) => h)
const cumulativeAxis = (asOf: string) => ({
  axis: (v: string) => v === 'now' ? t('当前', 'Now') : v,
  tooltip: (v: string) => t('截至 ', 'Through ') + (v === 'now' ? asOf : v),
})
const dayAxis = (days: string[], asOf: string, compare = false) => ({
  axis: (day: string) => asOf && day === days.at(-1) ? t('今天', 'Today') : days.length === 7 ? fmtWeekday(day) : fmtAxisDay(day),
  tooltip: (day: string) => {
    const label = compare ? fmtAxisDay(day) + t(' 对比 ', ' vs. ') + fmtAxisDay(addDays(day, -days.length)) : fmtLongDay(day)
    return asOf && day === days.at(-1) ? label + t(' · 截至 ', ' · Through ') + asOf : label
  },
})

function activityPoints(data: MetricResult, days: string[] | null) {
  const byApp = new Map<string, ActivityPoint[]>()
  const put = (app: string, index: number, point: ActivityPoint) => {
    if (!byApp.has(app)) byApp.set(app, [])
    byApp.get(app)![index] = point
  }
  if (days) {
    const indices = new Map(days.map((day, i) => [day, i]))
    for (const row of rows<ActivityPoint & { app: string; day: string }>(data, 'daily')) {
      const i = indices.get(row.day)
      if (i != null) put(row.app, i, row)
    }
  } else {
    for (const row of rows(data, 'hourly')) {
      put(String(row.app), num(row.hour), {
        current: row.today == null ? null : num(row.today), previous: num(row.yesterday),
        cumulative_current: row.cumulative_today == null ? null : num(row.cumulative_today),
        cumulative_previous: num(row.cumulative_yesterday),
      })
    }
  }
  return byApp
}

function dateLabel(from: string, to: string) {
  if (from === to) return from
  const format = from.slice(0, 4) === to.slice(0, 4) ? fmtAxisDay : (d: string) => d
  return format(from) + ' – ' + format(to)
}

export function GlobalOverview() {
  const { apps } = useMeta()
  const { order } = useAppOrder()
  const { pinnedApps } = usePrefs()
  const queryClient = useQueryClient()
  const [params] = useSearchParams()
  const f = useFilters('7')
  const pinnedOnly = params.get('scope') === 'pinned'
  const today = params.get('period') === 'today' && f.range !== 'custom'
  const custom = f.range === 'custom'
  const live = today || f.to === f.today
  const current = today ? t('今日', 'Today') : custom ? t('本期', 'Selected') : t(`近 ${f.range} 天`, `Last ${f.range} days`)
  const previous = today ? t('昨日', 'Yesterday') : custom ? t('上期', 'Prior') : t(`前 ${f.range} 天`, `Prior ${f.range} days`)
  const detailRange = custom ? '&from=' + f.from + '&to=' + f.to : today ? '&from=' + f.today + '&to=' + f.today : '&range=' + f.range
  const pinned = apps.filter((app) => pinnedApps.includes(app.bundle))
  const query = useQuery({
    queryKey: today ? ['today'] : ['global_activity', f.from, f.to],
    queryFn: () => today ? api.metric('today', {}) : api.metric('global_activity', { from: f.from, to: f.to }),
    enabled: !pinnedOnly || pinned.length > 0,
    refetchInterval: live ? 60_000 : false,
  })
  const listed = new Set(rows(query.data, 'apps').filter((r) => r.app).map((r) => String(r.bundle_id)))
  const pinnedListed = pinned.filter((app) => listed.has(app.bundle))
  const period = rows(query.data, 'period')[0]
  // A rolling range becomes a completed period at midnight in the server's reporting zone.
  const rolledOver = live && !!period && (today ? String(period.day) > f.today : period.now_local === '24:00')
  useEffect(() => {
    if (rolledOver) void queryClient.invalidateQueries({ queryKey: ['meta'] })
  }, [rolledOver, queryClient, query.dataUpdatedAt])
  const asOf = live && !rolledOver ? String(period?.now_local ?? '') : ''
  const days = today ? null : [...new Set(rows(query.data, 'daily').map((r) => String(r.day)))].sort()
  const dates = today && period ? fmtLongDay(String(period.day)) : dateLabel(f.from, f.to)
  const subtitle = period && !rolledOver && (live
    ? [dates, t('截至 ', 'As of ') + asOf, t('每分钟更新', 'Updates every minute')].join(' · ')
    : dates + t(' · 对比 ', ' · vs. ') + dateLabel(String(period.prev_from_day), String(period.prev_day)))
  return (
    <Page
      title={globalItem().label}
      subtitle={subtitle}
      actions={
        <div className="flex flex-wrap items-center gap-2 sm:gap-3">
          <Segmented
            ariaLabel={t('App 范围', 'App scope')} value={pinnedOnly ? 'pinned' : 'all'}
            options={[
              { value: 'all', label: t('全部 App', 'All apps') + ' · ' + (query.data ? listed.size : '–') },
              { value: 'pinned', label: t('已置顶', 'Pinned') + ' · ' + (order.data && (query.data || !pinned.length) ? pinnedListed.length : '–') },
            ]}
            onChange={(scope) => f.set({ scope: scope === 'pinned' ? scope : null })}
          />
          <DateRangeControl includeToday value={today ? 'today' : f.range} from={today ? f.today : f.from} to={f.to} max={f.today}
            onPreset={(v) => f.set({ period: v === 'today' ? 'today' : null, range: v === 'today' ? null : v, from: null, to: null })}
            onApply={(from, to) => f.set({ period: null, range: null, from, to })} />
        </div>
      }
    >
      {pinnedOnly && !pinned.length ? (
        <QueryState loading={order.isPending} error={order.error} onRetry={() => order.refetch()}>
          <Card><EmptyState title={t('还没有置顶的 App', 'No pinned apps yet')}
            hint={t('在设置中置顶你关心的 App，就能单独查看它们的汇总。', 'Pin apps in Settings to see their combined activity here.')} /></Card>
        </QueryState>
      ) : query.error instanceof ApiError && query.error.body.code === 'incomplete_comparison' ? (
        <Card><EmptyState title={t('上期部分数据已过保留期', 'Some prior events have expired')}
          hint={t('无法按当前时刻对比。请缩短日期范围，或将结束日期选在昨天及以前。',
            'A same-time comparison needs raw events. Shorten the range or choose an end date before today.')} /></Card>
      ) : (
        <QueryState loading={query.isPending} error={query.error} onRetry={() => query.refetch()} empty={!(pinnedOnly ? pinnedListed.length : listed.size)}
          emptyHint={pinnedOnly && t('置顶的 App 在这段时间没有埋点数据', 'The pinned apps sent no events in this period')}>
          {query.data && period && <ActivitySummary key={today ? 'today' : 'daily'} data={query.data} pinnedOnly={pinnedOnly}
            timeline={{ days, asOf, hour: num(period.hour), current, previous, detailRange }} />}
        </QueryState>
      )}
      <AppleApps only={pinnedOnly ? pinnedApps : undefined} />
    </Page>
  )
}

function ActivitySummary({ data, pinnedOnly, timeline }: {
  data: MetricResult; pinnedOnly: boolean; timeline: Timeline
}) {
  const { apps } = useMeta()
  const { pinnedApps, absoluteChange } = usePrefs()
  const selected = rows(data, 'apps').filter((r) => r.app && (!pinnedOnly || pinnedApps.includes(String(r.bundle_id))))
  const measured = selected.filter((r) => r.analytics)
  const byKey = new Map(measured.map((r) => [r.app, r]))
  const points = activityPoints(data, timeline.days)
  const activity = apps.flatMap((app) => {
    const row = byKey.get(app.key)
    if (!row) return []
    return [{ app, current: num(row.active_users), previous: num(row.prev_active_users), points: points.get(app.key) ?? [] }]
  }).sort((a, b) => pinRank(pinnedApps, a.app.bundle) - pinRank(pinnedApps, b.app.bundle) || b.current - a.current)
  const active = activity.filter((a) => a.current > 0)
  const kpi = (field: string, label: string, info: string, suffix: string) => {
    const counted = field === 'sales' ? selected : measured // sales come from App Store notifications, not the SDK
    const sum = (key: string) => counted.reduce((total, r) => total + num(r[key]), 0)
    const current = sum(field)
    const previous = sum('prev_' + field)
    const absolute = absoluteChange || (previous === 0 && current !== 0)
    return (
      <KpiCard label={label} value={fmtInt(counted.length ? current : null)} info={info} suffix={suffix}
        note={counted.length > 0 && counted.every((r) => r['prev_' + field] != null) && <>
          <DeltaBadge value={absolute ? current - previous : delta(current, previous)} format={absolute ? fmtInt : undefined} />
          <span className="num text-caption text-text-3">{(timeline.days ? timeline.previous : t('昨日同期', 'Yesterday')) + ' ' + fmtInt(previous)}</span>
        </>}
      />
    )
  }
  return (
    <>
      <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
        {kpi('active_users', t(timeline.current + '活跃', 'Active users'),
          t('所选时段内，每款 App 按安装 ID 去重后相加。同一人使用两款 App 会计两次。', 'Distinct installations over the period, summed across apps. Someone using two apps counts twice.'), t('人', ''))}
        {kpi('new_users', t('真新增', 'New users'),
          t('所选时段内首次使用正式版，且首次使用日与下载日一致。缺少下载时间时按首次使用时间计算。', 'First production use was within the period and on the recorded download day. Missing download times default to first activity.'), t('人', ''))}
        {kpi('sessions', t('会话次数', 'Sessions'),
          t('所选时段内开始的会话总次数。', 'Sessions started in this period.'), t('次', ''))}
        {kpi('sales', t('付费成交', 'Paid sales'),
          t('App Store 通知中售价大于零的成交笔数，包含续订。', 'Paid transactions in App Store notifications, including renewals.'), t('笔', ''))}
      </div>
      {activity.length > 0 && (
        <>
          <div className="grid gap-4 sm:gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(350px,1fr)]">
            <AppTrends key={pinnedOnly ? 'pinned' : 'all'} activity={activity} active={active} timeline={timeline} pinnedOnly={pinnedOnly} />
            <ActivityRanking activity={activity} timeline={timeline} groups={trendGroups(apps, active, active.slice(0, 7))} />
          </div>
          <OverallComparison activity={activity} timeline={timeline} />
        </>
      )}
    </>
  )
}

const defaultLineCount = 5

// Reserve the default lines' colors first. Resolve collisions in catalog order so
// sorting or hiding a line never changes the colors of the other apps.
function trendGroups(catalog: AppMeta[], active: AppActivity[], chosen: AppActivity[]) {
  const keys = new Set(chosen.map(({ app }) => app.key))
  const colors = new Map<string, string>()
  function assign(apps: AppMeta[]) {
    const available = paletteSlots.filter((slot) => ![...colors.values()].includes(slot))
    for (const app of apps) {
      const i = available.indexOf(app.color)
      if (i >= 0) colors.set(app.key, available.splice(i, 1)[0])
    }
    for (const app of apps) {
      if (!colors.has(app.key)) colors.set(app.key, available.shift()!)
    }
  }
  const defaults = new Set(active.slice(0, defaultLineCount).map(({ app }) => app.key))
  assign(catalog.filter((app) => defaults.has(app.key)))
  for (const key of defaults) if (!keys.has(key)) colors.delete(key)
  assign(catalog.filter((app) => keys.has(app.key) && !colors.has(app.key)))
  const groups = chosen.map((a) => ({
    key: a.app.key, label: a.app.name, color: slotColor(colors.get(a.app.key)), items: [a], total: a.current,
  }))
  const others = active.filter(({ app }) => !keys.has(app.key))
  if (others.length) groups.push({
    key: '', label: t('其他', 'Others'), color: 'var(--text-3)', items: others,
    total: others.reduce((sum, a) => sum + a.current, 0),
  })
  return groups
}

type Measure = 'cumulative' | 'interval'

function MeasureSwitch({ daily, label, value, onChange }: {
  daily: boolean; label: string; value: Measure; onChange: (value: Measure) => void
}) {
  const cumulative = { value: 'cumulative' as const, label: t('累计', 'Cumulative') }
  const interval = { value: 'interval' as const, label: daily ? t('每日', 'Daily') : t('每小时', 'Hourly') }
  return <Segmented size="sm" value={value} onChange={onChange} ariaLabel={label}
    options={daily ? [interval, cumulative] : [cumulative, interval]} />
}

function AppTrends({ activity, active, timeline, pinnedOnly }: {
  activity: AppActivity[]; active: AppActivity[]; timeline: Timeline; pinnedOnly: boolean
}) {
  const { apps } = useMeta()
  const { days, hour, asOf } = timeline
  const [mode, setMode] = useState<Measure>(days ? 'interval' : 'cumulative')
  const [hidden, setHidden] = useState<string[]>([])
  const [params, setParams] = useSearchParams()
  const compareKey = pinnedOnly ? 'pinnedCompare' : 'compare'
  const othersKey = pinnedOnly ? 'pinnedOthers' : 'others'
  const showOthers = params.get(othersKey) === '1'
  const defaults = active.slice(0, defaultLineCount)
  const byKey = new Map(activity.map((a) => [a.app.key, a]))
  const selected = [...new Set(params.get(compareKey)?.split(','))]
    .flatMap((key) => byKey.get(key) ?? []).slice(0, paletteSlots.length)
  const groups = trendGroups(apps, active, selected.length ? selected : defaults)
  const setComparison = (keys: string[] | null) => {
    const next = new URLSearchParams(params)
    if (keys) next.set(compareKey, keys.join(','))
    else {
      next.delete(compareKey)
      next.delete(othersKey)
    }
    setHidden([])
    setParams(next, { replace: true })
  }
  const toggleOthers = () => {
    const next = new URLSearchParams(params)
    if (showOthers) next.delete(othersKey)
    else next.set(othersKey, '1')
    setParams(next, { replace: true })
  }
  const elapsed = days ? days.map((_, i) => i) : hours.slice(0, hour + 1)
  const hasCumulative = groups.every((g) => g.items.every((a) => a.points[elapsed.length - 1]?.cumulative_current != null))
  const cumulative = mode === 'cumulative' && hasCumulative
  const hasVisibleApp = groups.some((g) => g.key && !hidden.includes(g.key))
  const visible = groups.filter((g) => g.key ? !hasVisibleApp || !hidden.includes(g.key) : showOthers)
  const lastApp = visible.filter((g) => g.key).length === 1
  const series = visible.map((g) => {
    const data = elapsed.map((i) => g.items.reduce((n, a) => n + num(a.points[i]?.[cumulative ? 'cumulative_current' : 'current']), 0))
    return { name: g.label, color: g.color, dashed: !g.key, data: !days && cumulative ? [0, ...data] : data, markEnd: true, markPoints: !!days && days.length <= 14 }
  })
  const labels = days ?? (cumulative ? [...elapsed.map(clock), 'now'] : elapsed.map(String))
  const lastDay = days?.at(-1)
  const endLabel = lastDay && !cumulative ? (asOf ? t('今日', 'Today') : fmtAxisDay(lastDay)) : ''
  const definition = days
    ? t('每日按天去重。累计从所选时段的第一天起去重，同一安装跨天活跃只算一次。', 'Daily counts distinct installations each day. Cumulative counts each installation once across the period.')
    : t('累计按每个安装 ID 今天第一次活跃的时间计入。每小时在各小时内分别去重。', 'Cumulative counts each installation at its first activity today. Hourly counts distinct installations in each hour.')
  return (
    <Card title={days ? t(timeline.current + '活跃趋势', 'Activity by day') : t('今日活跃趋势', "Today's activity")}
      info={definition + t('默认对比最多 5 款活跃 App，置顶优先。点图例可切换曲线。「其他」合计其余活跃 App。选择仅影响本图。', ' The chart starts with up to five active apps, pinned first. Tap a legend item to toggle it. Others sums the remaining active apps. Changes affect only this chart.')}
      actions={<>
        {activity.length > 1 && !!groups.length && <ActivityComparison
          activity={activity} defaults={defaults.map((a) => a.app.key)}
          selected={selected.length ? selected.map((a) => a.app.key) : null} onApply={setComparison} />}
        {hasCumulative && !!groups.length && <MeasureSwitch daily={!!days} value={mode} onChange={setMode} label={t('活跃统计方式', 'Activity measure')} />}
      </>}
    >
      {!groups.length ? <EmptyState className="min-h-72" title={days ? t('所选时段没有活跃用户', 'No activity in this period') : t('今天还没有活跃用户', 'No active users yet today')} /> : (
        <>
          <div className="mb-4 grid grid-cols-2 gap-x-3.5 gap-y-1 sm:flex sm:flex-wrap sm:items-center">
            {groups.map(({ key, label, color, total, items }) => {
              const shown = key ? !hasVisibleApp || !hidden.includes(key) : showOthers
              const otherLabel = t(`其他 ${items.length} 款`, `Others (${items.length})`)
              const endCount = endLabel ? items.reduce((n, a) => n + num(a.points.at(-1)?.current), 0) : null
              return (
                <button key={key} type="button" aria-label={label} aria-pressed={shown} disabled={!!key && shown && lastApp}
                  className={clsx('press inline-flex h-8 max-w-full items-center gap-1 text-small sm:h-7 font-medium disabled:cursor-default', shown ? 'text-text-2' : key ? 'text-text-3 line-through' : 'text-text-2 hover:text-primary')}
                  onClick={() => key ? setHidden(shown ? [...(hasVisibleApp ? hidden : []), key] : hidden.filter((k) => k !== key)) : toggleOthers()}>
                  {key
                    ? <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: shown ? color : 'var(--text-3)' }} />
                    : shown ? <span className="w-4 shrink-0 border-t-2 border-dashed border-text-3" /> : <CirclePlus size={15} aria-hidden />}
                  <span className="truncate">{key ? label : otherLabel}</span>
                  {(key || shown) && endLabel && <span className="shrink-0 text-caption font-normal text-text-3">{endLabel}</span>}
                  {(key || shown) && (cumulative || endCount != null) && <span className={clsx('num font-semibold', shown && 'text-text')}>{fmtInt(endCount ?? total)}</span>}
                </button>
              )
            })}
          </div>
          <TrendChart x={labels} series={series} height={318} format={fmtInt} legend={false} minInterval={1}
            showTotal={series.length > 1 && series.length === groups.length}
            xFormat={days ? dayAxis(days, asOf) : cumulative ? cumulativeAxis(asOf) : {
              axis: (v) => clock(Number(v)),
              tooltip: (v) => Number(v) === hour ? clock(hour) + '–' + asOf : range(Number(v)),
            }}
          />
        </>
      )}
    </Card>
  )
}

function OverallComparison({ activity, timeline }: { activity: AppActivity[]; timeline: Timeline }) {
  const { days, hour, asOf } = timeline
  const [mode, setMode] = useState<Measure>('interval')
  const last = days ? days.length - 1 : hour
  const hasCumulative = activity.every((a) => a.points[last]?.cumulative_current != null)
  const cumulative = mode === 'cumulative' && hasCumulative
  const labels = days ?? (cumulative ? [...hours.slice(0, hour + 1).map(clock), 'now'] : hours.map(String))
  const values = (key: 'current' | 'previous') => labels.map((_, i) => {
    if (!cumulative) return key === 'current' && i > last ? null : activity.reduce((total, a) => total + num(a.points[i]?.[key]), 0)
    if (!days && i === 0) return 0
    // The full hour yesterday extends beyond our cutoff. Use the same-time totals for the final point.
    if (i === labels.length - 1) return activity.reduce((total, a) => total + a[key], 0)
    const index = days ? i : i - 1
    return activity.reduce((total, a) => total + num(a.points[index]?.[key === 'current' ? 'cumulative_current' : 'cumulative_previous']), 0)
  })
  const current = values('current')
  const previous = values('previous')
  const peak = Math.max(...current.map((v) => v ?? 0))
  const peakIndex = current.indexOf(peak)
  const peakTime = days ? fmtAxisDay(days[peakIndex]) : peakIndex === hour ? clock(hour) + '–' + asOf : range(peakIndex)
  return (
    <Card title={t('整体活跃对比', 'Overall activity')}
      info={days
        ? t('与紧邻的上个等长时段逐日对比。包含今天时，两段末日都统计到当前时刻。累计在每段内分别去重。', 'Compare with the preceding period of equal length. If the range includes today, both final days stop at the same time. Cumulative counts are distinct within each period.')
        : t('每小时分别去重，昨天展示全天，今天只统计到当前时刻。累计按日去重，两天都截至同一时刻。', 'Hourly counts distinct users each hour, showing all of yesterday and today so far. Cumulative compares daily unique users at the same cutoff.')}
      actions={<div className="flex flex-wrap items-center gap-3">
        {!cumulative && peak > 0 && <span className="num text-small text-text-2">{(days ? t('日活峰值 ', 'Peak day ') : t('今日高峰 ', 'Peak today ')) + peakTime + ' · ' + fmtInt(peak) + t(' 人', ' users')}</span>}
        {hasCumulative && <MeasureSwitch daily={!!days} value={mode} onChange={setMode} label={t('整体对比方式', 'Overall measure')} />}
      </div>}>
      <TrendChart height={210} x={labels} format={fmtInt} minInterval={1}
        xFormat={days ? dayAxis(days, asOf, true) : cumulative ? cumulativeAxis(asOf) : {
          axis: (v) => clock(Number(v)),
          tooltip: (v) => range(Number(v)) + (Number(v) === hour ? t(' · 今日截至 ', ' · Today through ') + asOf : ''),
        }}
        series={[
          { name: timeline.current, type: cumulative ? 'line' : 'bar', color: 'var(--c1)', data: current, area: cumulative, markEnd: cumulative, markPoints: !!days && days.length <= 14 },
          { name: timeline.previous, color: 'var(--c2)', data: previous, markEnd: cumulative, markPoints: !!days && days.length <= 14 },
        ]}
      />
    </Card>
  )
}
