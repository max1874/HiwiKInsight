// App icon and name, with a pin mark, for tables and feeds
import clsx from 'clsx'
import { Pin } from 'lucide-react'
import { useMeta } from '../data'
import { t, usePrefs } from '../prefs'
import { AppIcon } from './AppIcon'

export function AppIdentity({ bundle, name, compact }: { bundle: string; name: string; compact?: boolean }) {
  const { apps } = useMeta()
  const { pinnedApps } = usePrefs()
  const app = apps.find((a) => a.bundle === bundle) ?? { name, color: 'purple' }
  return (
    <span className={clsx('flex shrink-0 items-center', compact ? 'gap-2' : 'h-12 gap-2.5 text-body font-medium')}>
      <AppIcon app={app} size={compact ? 20 : 28} />
      <span className={clsx('truncate', compact ? 'w-16 text-text-2' : 'max-w-28 sm:max-w-52')} title={name}>{name}</span>
      {!compact && pinnedApps.includes(bundle) && (
        <span className="inline-flex text-primary" title={t('已置顶', 'Pinned')}>
          <Pin size={13} fill="currentColor" aria-hidden />
          <span className="sr-only">{t('已置顶', 'Pinned')}</span>
        </span>
      )}
    </span>
  )
}
