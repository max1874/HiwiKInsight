// Apps that send no events of their own: downloads, proceeds and usage as Apple reports them
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from 'react-router'
import { api, num, rows, type Cell } from '../api'
import { useMeta } from '../data'
import { addDays, delta, fmtAxisDay, fmtInt, fmtMoney } from '../format'
import { pinRank, t, usePrefs } from '../prefs'
import { AppIdentity } from './AppIdentity'
import { Card, DataTable, DeltaBadge, type Column } from './ui'

type Row = Record<string, Cell>

export function useAppleApps() {
  const { data } = useQuery({ queryKey: ['apple_apps'], queryFn: () => api.metric('apple_apps', {}) })
  return { apps: rows<Row>(data, 'apps'), period: rows(data, 'period')[0] }
}

export function AppleApps({ only }: { only?: string[] }) {
  const meta = useMeta()
  const navigate = useNavigate()
  const { pinnedApps } = usePrefs()
  const { apps, period } = useAppleApps()
  const shown = apps.filter((r) => !only || only.includes(String(r.bundle_id)))
  if (!shown.length) return null

  const compared = (key: string, title: string, current: string, previous: string): Column<Row> => ({
    key, title, align: 'right', sortValue: (r) => num(r[current]), render: (r) => (
      <span className="inline-flex items-center gap-2">
        {fmtInt(r[current])}
        {r[current] != null && <DeltaBadge value={delta(r[current], r[previous])} />}
      </span>
    ),
  })
  const columns: Column<Row>[] = [
    {
      key: 'app', title: 'App', render: (r) => (
        <AppIdentity bundle={String(r.bundle_id)} name={meta.apps.find((a) => a.bundle === r.bundle_id)?.name ?? String(r.asc_name)} />
      ),
    },
    {
      key: 'day', title: period?.day ? t(`${fmtAxisDay(String(period.day))} 下载`, `Downloads ${fmtAxisDay(String(period.day))}`) : t('下载', 'Downloads'),
      align: 'right', sortValue: (r) => num(r.downloads), render: (r) => fmtInt(r.downloads),
    },
    compared('week', t('近 7 天下载', 'Downloads (7d)'), 'downloads_7d', 'prev_downloads_7d'),
    { key: 'proceeds', title: t('近 30 天到手', 'Proceeds (30d)'), align: 'right', sortValue: (r) => num(r.proceeds_30d), render: (r) => fmtMoney(r.proceeds_30d) },
    compared('devices', t('周活跃设备', 'Weekly devices'), 'week_devices', 'prev_week_devices'),
    compared('sessions', t('周会话', 'Weekly sessions'), 'week_sessions', 'prev_week_sessions'),
  ]
  const week = period?.week ? `${fmtAxisDay(String(period.week))}–${fmtAxisDay(addDays(String(period.week), 6))}` : null
  return (
    <Card
      title={t('Apple 统计的 App', 'Measured by Apple')}
      info={t('这些 App 没有接入埋点，数字来自 Apple，不计入本页的合计。下载和到手收入来自销售报表，晚 1～2 天。设备和会话每周一份，只含同意共享分析数据的用户，实际更多；周内更新过版本的设备可能重复计数，人数太少时 Apple 不给数字。',
        'These apps send no events, so the numbers come from Apple and are not part of the totals on this page. Downloads and proceeds come from sales reports, one to two days behind. Devices and sessions come weekly and cover only people who share analytics, so real usage is higher; a device that updated during the week may count twice, and Apple gives no number when there are too few.')}
      actions={week && <span className="num text-small text-text-2">{t(`设备与会话：${week} 这一周`, `Devices and sessions: week of ${week}`)}</span>}
    >
      <DataTable
        columns={columns}
        data={shown}
        rowKey={(r) => String(r.bundle_id)}
        rowPriority={(r) => pinRank(pinnedApps, String(r.bundle_id))}
        defaultSort={{ key: 'week', desc: true }}
        onRowClick={(r) => r.app && navigate(`/acquisition?app=${r.app}`)}
      />
    </Card>
  )
}
