import type { ReactNode } from 'react'

import { ConnectionIndicator } from '@/components/ConnectionIndicator'
import { useLiveTelemetry } from '@/features/telemetry/LiveTelemetryProvider'
import { cn } from '@/utils/format'

export type View = 'overview' | 'devices'

interface AppShellProps {
  view: View
  onViewChange: (view: View) => void
  now: number
  children: ReactNode
}

const navigation: Array<{ id: View; label: string; hint: string }> = [
  { id: 'overview', label: 'Overview', hint: 'Fleet map and live metrics' },
  { id: 'devices', label: 'Devices', hint: 'Per-device telemetry' },
]

export function AppShell({ view, onViewChange, now, children }: AppShellProps) {
  const { status, lastEventAt } = useLiveTelemetry()

  return (
    <div className="flex min-h-screen bg-surface-base">
      <aside className="hidden w-60 shrink-0 flex-col border-r border-line bg-surface-raised lg:flex">
        <div className="flex items-center gap-2.5 border-b border-line px-5 py-4">
          <span className="grid h-7 w-7 place-items-center rounded-md bg-ink-strong text-[11px] font-bold text-white">
            TS
          </span>
          <div>
            <p className="text-sm font-semibold leading-tight text-ink-strong">Telemetry</p>
            <p className="text-[11px] leading-tight text-ink-faint">Operations console</p>
          </div>
        </div>

        <nav className="flex-1 space-y-1 px-3 py-4" aria-label="Main">
          {navigation.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => onViewChange(item.id)}
              aria-current={view === item.id ? 'page' : undefined}
              className={cn(
                'w-full rounded-md px-3 py-2 text-left transition-colors duration-150',
                view === item.id ? 'bg-accent-soft text-accent' : 'text-ink-muted hover:bg-surface-sunken',
              )}
            >
              <span className="block text-[13px] font-semibold">{item.label}</span>
              <span className="block text-[11px] text-ink-faint">{item.hint}</span>
            </button>
          ))}
        </nav>

        <div className="border-t border-line px-5 py-4">
          <p className="metric-label">Ingestion</p>
          <p className="mt-1 text-xs text-ink-muted">MQTT → PostgreSQL → WebSocket</p>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex flex-wrap items-center justify-between gap-3 border-b border-line bg-surface-raised/95 px-5 py-3 backdrop-blur">
          <div className="flex items-center gap-3">
            <div className="lg:hidden">
              <label htmlFor="view-select" className="sr-only">
                Select view
              </label>
              <select
                id="view-select"
                value={view}
                onChange={(event) => onViewChange(event.target.value as View)}
                className="rounded-md border border-line bg-surface-raised px-2 py-1 text-xs font-semibold text-ink-strong"
              >
                {navigation.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.label}
                  </option>
                ))}
              </select>
            </div>
            <h1 className="text-sm font-semibold text-ink-strong">
              {navigation.find((item) => item.id === view)?.label}
            </h1>
          </div>

          <ConnectionIndicator status={status} lastEventAt={lastEventAt} now={now} />
        </header>

        <main className="min-w-0 flex-1 px-5 py-5">{children}</main>
      </div>
    </div>
  )
}
