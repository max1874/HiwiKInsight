import { useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { useLocation } from 'react-router'
import { ChevronDown, ChevronUp, GripVertical, Pin } from 'lucide-react'
import type { AppOrderUpdate } from '../api'
import { useMeta } from '../data'
import { legacyPins, t, useAppOrder } from '../prefs'
import { AppIcon } from './AppIcon'
import { Card, QueryState } from './ui'

const moveButton = 'press flex size-11 items-center justify-center rounded-full text-text-2 enabled:hover:bg-fill disabled:opacity-30 max-[375px]:w-9 sm:size-9'

// Keep the captured handle in its original DOM position until release. Moving it in
// the document mid-gesture can lose touch capture and dispatch a click to another row.
function dragPin(event: ReactPointerEvent<HTMLSpanElement>, from: number, count: number, done: (to: number) => void) {
  const handle: HTMLSpanElement = event.currentTarget
  const { pointerId, clientY: startY } = event
  const list = handle.closest('ol')!
  const rows = Array.from(list.children).slice(0, count) as HTMLLIElement[]
  const row = rows[from]
  const height = rows[0].getBoundingClientRect().height
  const grab = startY - row.getBoundingClientRect().top
  const controller = new AbortController()
  const options = { signal: controller.signal }
  let x = event.clientX, y = startY, target = from, frame = 0
  let lastTime = performance.now()
  handle.setPointerCapture(pointerId)

  function position() {
    const { top, left, right } = list.getBoundingClientRect()
    if (x < left || x > right || y < top || y >= top + count * height || y < 0 || y >= window.innerHeight) return -1
    const slot = Math.max(0, Math.min(count - 1, (y - top - grab) / height))
    row.style.transform = `translateY(${(slot - from) * height}px)`
    return Math.round(slot)
  }

  function render(time: number) {
    const bounds = list.getBoundingClientRect()
    const bottom = bounds.top + count * height
    const edge = 56
    const speed = y < 2 * edge && bounds.top < edge ? -Math.min(1, (2 * edge - y) / edge)
      : y > window.innerHeight - edge && bottom > window.innerHeight ? (y - window.innerHeight + edge) / edge : 0
    if (speed && x >= bounds.left && x <= bounds.right && y >= 0 && y < window.innerHeight) {
      window.scrollBy({ top: speed * Math.min(time - lastTime, 32) * 0.65, behavior: 'instant' })
    }
    lastTime = time
    const to = position()
    if (to !== target) {
      target = to
      if (to < 0) row.style.transform = ''
      row.style.opacity = to < 0 ? '0.5' : ''
      rows.forEach((item, i) => {
        if (i === from) return
        const shift = i > from && i <= to ? -height : to >= 0 && i >= to && i < from ? height : 0
        item.style.transform = shift ? `translateY(${shift}px)` : ''
      })
    }
    frame = requestAnimationFrame(render)
  }

  function finish(to: number) {
    controller.abort()
    cancelAnimationFrame(frame)
    if (handle.hasPointerCapture(pointerId)) handle.releasePointerCapture(pointerId)
    rows.forEach((item) => { item.style.transform = '' })
    row.style.opacity = ''
    done(to)
  }
  const cancel = () => finish(-1)
  handle.addEventListener('pointermove', (e) => {
    if (e.pointerId !== pointerId) return
    x = e.clientX
    y = e.clientY
    if (!frame && Math.abs(y - startY) > 4) frame = requestAnimationFrame(render)
  }, options)
  handle.addEventListener('pointerup', (e) => {
    if (e.pointerId !== pointerId) return
    x = e.clientX
    y = e.clientY
    finish(frame ? position() : -1)
  }, options)
  for (const type of ['pointercancel', 'lostpointercapture'] as const) {
    handle.addEventListener(type, (e) => { if (e.pointerId === pointerId) cancel() }, options)
  }
  window.addEventListener('blur', cancel, options)
  window.addEventListener('keydown', (e) => { if (e.key === 'Escape') cancel() }, options)
  return cancel
}

export function AppOrderSettings() {
  const { apps } = useMeta()
  const { order, save } = useAppOrder()
  const [dragging, setDragging] = useState<number | null>(null)
  const cancelDrag = useRef<(() => void) | null>(null)
  const busy = save.isPending || !order.data || order.isError
  const locked = busy || dragging !== null
  const apply = (update: AppOrderUpdate, importing = false) => {
    if (order.data) save.mutate({ account: order.data.account, update, importing })
  }
  const setPinnedApps = (pinned_apps: string[]) => apply({ pinned_apps })
  const { hash } = useLocation()
  const anchor = useRef<HTMLDivElement>(null)
  const keyboardTarget = useRef<HTMLButtonElement | null>(null)

  // A background refresh may replace the order while a pointer is down.
  useLayoutEffect(() => () => cancelDrag.current?.(), [order.data, apps, busy])

  useLayoutEffect(() => {
    if (hash === '#app-order') {
      anchor.current?.focus({ preventScroll: true })
      anchor.current?.scrollIntoView({ block: 'start' })
    }
  }, [hash])

  // Moving a focused row in the DOM can drop keyboard focus, especially at the ends of the list.
  useLayoutEffect(() => {
    const button = keyboardTarget.current
    if (!button || save.isPending) return
    const next = button.isConnected && !button.disabled ? button : button.closest('li')?.querySelector<HTMLButtonElement>('button:enabled')
    if (document.activeElement === document.body || document.activeElement === button) (next ?? anchor.current)?.focus({ preventScroll: true })
    keyboardTarget.current = null
  }, [save.isPending, order.data])

  const byBundle = new Map(apps.map((app) => [app.bundle, app]))
  // The query remains authoritative. An unsuccessful save automatically drops the preview.
  const pending = save.isPending ? save.variables.update : undefined
  const current = pending && 'pinned_apps' in pending ? pending.pinned_apps : order.data?.pinned_apps
  const pins = (current ?? []).filter((bundle) => byBundle.has(bundle))
  const pinned = pins.map((bundle) => byBundle.get(bundle)!)
  const ordered = [...pinned, ...apps.filter((app) => !pins.includes(app.bundle))]
  const legacy = order.data?.customized ? [] : legacyPins().filter((bundle) => byBundle.has(bundle))

  function move(index: number, offset: number) {
    const next = [...pins]
    const [bundle] = next.splice(index, 1)
    next.splice(index + offset, 0, bundle)
    setPinnedApps(next)
  }

  function startDrag(event: ReactPointerEvent<HTMLSpanElement>, index: number) {
    if (locked || cancelDrag.current || !event.isPrimary || event.button !== 0) return
    event.preventDefault()
    cancelDrag.current = dragPin(event, index, pins.length, (to) => {
      cancelDrag.current = null
      setDragging(null)
      if (to >= 0 && to !== index) move(index, to - index)
    })
    setDragging(index)
  }

  return (
    <div
      id="app-order"
      ref={anchor}
      tabIndex={-1}
      className="scroll-mt-20 focus:outline-none"
      onClickCapture={(e) => {
        if (e.detail === 0 && e.target instanceof HTMLElement) keyboardTarget.current = e.target.closest('button')
      }}
    >
      <Card
        title={t('App 排序', 'App order')}
        actions={
          <button
            type="button"
            className="press min-h-8 rounded-full px-2 text-small font-medium text-primary enabled:hover:bg-primary-soft disabled:text-text-3"
            disabled={locked || !order.data?.customized}
            title={t('使用服务器预设的置顶顺序', 'Use the default order set on the server')}
            onClick={() => apply({ reset: true })}
          >
            {t('恢复默认', 'Reset to default')}
          </button>
        }
      >
        <p className="-mt-2 mb-2 text-small text-text-2">
          {t('置顶的 App 在各看板和 App 选择器中优先显示。拖动手柄或点击箭头调整顺序。', 'Pinned apps appear first on dashboards and in the app picker. Drag a handle or use the arrows to reorder them.')}
        </p>
        <QueryState loading={order.isPending} error={order.error} onRetry={() => order.refetch()} height={112}>
          {legacy.length > 0 && (
            <div className="my-3 flex flex-wrap items-center gap-2 rounded-sm bg-fill px-3 py-2 text-small">
              <span className="min-w-0 flex-1 basis-60 text-text-2">
                {t('此浏览器曾置顶 ', 'Previously pinned in this browser ')}
                {legacy.map((id) => byBundle.get(id)!.name).join(t('、', ', '))}
                {t('。导入后将替换当前顺序。', '. Importing replaces the current order.')}
              </span>
              <button type="button" className="press h-9 px-2 font-medium text-primary disabled:opacity-40"
                disabled={locked} onClick={() => apply({ pinned_apps: legacy }, true)}>
                {t('导入排序', 'Import order')}
              </button>
            </div>
          )}
          <span className="sr-only" role="status">
            {pins.length
              ? t('置顶顺序', 'Pinned order') + ' ' + pinned.map((app) => app.name).join(t('、', ', '))
              : t('未置顶任何 App', 'No pinned apps')}
          </span>
          <fieldset className="min-w-0" disabled={locked} aria-busy={save.isPending}>
            {/* Scroll anchoring can pull the dropped row offscreen after a long drag. */}
            <ol className={dragging !== null ? 'cursor-grabbing select-none' : undefined} style={{ overflowAnchor: 'none' }}>
              {ordered.map((app, index) => {
                const isPinned = index < pins.length
                return (
                  <li key={app.bundle} className={`flex min-h-12 items-center gap-2 border-b border-border py-1 last:border-0 max-[375px]:gap-1 sm:gap-3 ${dragging === index
                    ? 'relative z-10 rounded-sm bg-surface shadow-pop ring-1 ring-primary/50'
                    : dragging !== null ? 'motion-safe:transition-transform motion-safe:duration-150' : ''}`}>
                    <AppIcon app={app} size={28} />
                    <span className="min-w-0 flex-1 truncate text-body font-medium" title={app.name}>{app.name}</span>
                    {isPinned && (
                      <div className="flex shrink-0">
                        {pins.length > 1 && (
                          <span
                            aria-hidden
                            data-drag-handle={app.bundle}
                            title={t(`拖动调整 ${app.name} 的顺序`, `Drag to reorder ${app.name}`)}
                            onPointerDown={(event) => startDrag(event, index)}
                            onContextMenu={(event) => event.preventDefault()}
                            className={`flex size-11 touch-none items-center justify-center rounded-full select-none sm:size-9 ${dragging === index
                              ? 'cursor-grabbing bg-primary-soft text-primary'
                              : busy ? 'opacity-30' : 'cursor-grab text-text-2 hover:bg-fill'}`}
                          >
                            <GripVertical size={18} strokeWidth={2} />
                          </span>
                        )}
                        <button type="button" className={moveButton} disabled={index === 0}
                          aria-label={t(`上移 ${app.name}`, `Move ${app.name} up`)} onClick={() => move(index, -1)}>
                          <ChevronUp size={17} aria-hidden />
                        </button>
                        <button type="button" className={moveButton} disabled={index === pins.length - 1}
                          aria-label={t(`下移 ${app.name}`, `Move ${app.name} down`)} onClick={() => move(index, 1)}>
                          <ChevronDown size={17} aria-hidden />
                        </button>
                      </div>
                    )}
                    <button
                      type="button"
                      aria-label={isPinned ? t(`取消置顶 ${app.name}`, `Unpin ${app.name}`) : t(`置顶 ${app.name}`, `Pin ${app.name}`)}
                      onClick={() => setPinnedApps(isPinned ? pins.filter((id) => id !== app.bundle) : [...pins, app.bundle])}
                      className="press flex h-11 shrink-0 items-center rounded-full sm:h-9"
                    >
                      <span className={`inline-flex h-8 min-w-20 items-center justify-center gap-1.5 rounded-full px-2.5 text-small font-medium transition-ui max-[405px]:min-w-16 max-[405px]:px-1.5 max-[355px]:min-w-9 ${isPinned ? 'bg-primary-soft text-primary' : 'bg-fill text-text-2 hover:bg-fill-strong'}`}>
                        <Pin size={14} strokeWidth={1.75} fill={isPinned ? 'currentColor' : 'none'} aria-hidden className="min-[355px]:max-[405px]:hidden" />
                        <span className="max-[355px]:sr-only">{isPinned ? t('取消置顶', 'Unpin') : t('置顶', 'Pin')}</span>
                      </span>
                    </button>
                  </li>
                )
              })}
            </ol>
          </fieldset>
          <div className="mt-2 flex min-h-9 flex-wrap items-center justify-between gap-2 text-small">
            {save.isError ? (
              <div role="alert" className="flex items-center gap-2 text-danger">
                {t('保存失败', 'Could not save')}
                {(!save.variables.importing || !order.data?.customized) && (
                  <button type="button" disabled={locked} className="press h-9 px-2 font-medium text-primary" onClick={() => save.mutate(save.variables)}>
                    {t('重试', 'Retry')}
                  </button>
                )}
              </div>
            ) : (
              <span role="status" className="text-text-2">
                {save.isPending ? t('正在保存…', 'Saving…') : order.data?.customized
                  ? t('已保存自定义排序', 'Custom order saved')
                  : t('使用默认排序', 'Using the default order')}
              </span>
            )}
            {pins.length > 0 && (
              <button type="button" className="press h-9 px-2 font-medium text-primary disabled:opacity-40"
                disabled={locked} onClick={() => setPinnedApps([])}>
                {t('取消全部置顶', 'Unpin all')}
              </button>
            )}
          </div>
        </QueryState>
      </Card>
    </div>
  )
}
