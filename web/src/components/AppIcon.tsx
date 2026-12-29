import { useState } from 'react'
import type { AppMeta } from '../api'
import { slotColor } from '../data'

type IconApp = Pick<AppMeta, 'name' | 'color' | 'icon_url'>

export function AppIcon({ app, size = 28 }: { app: IconApp; size?: number }) {
  const [failed, setFailed] = useState<string>()
  const src = app.icon_url
  const color = slotColor(app.color)
  return (
    <span
      aria-hidden
      className="relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-[23%] font-semibold text-text after:pointer-events-none after:absolute after:inset-0 after:rounded-[inherit] after:border after:border-text/10"
      style={{ width: size, height: size, fontSize: size * 0.5, background: `color-mix(in srgb, ${color} 20%, var(--surface))` }}
    >
      {src && src !== failed
        ? <img className="size-full object-cover" src={src} alt="" onError={() => setFailed(src)} />
        : Array.from(app.name.trim())[0]?.toUpperCase()}
    </span>
  )
}
