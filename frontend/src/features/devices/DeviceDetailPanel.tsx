import { useEffect, useRef } from 'react'

import { SkeletonRows } from '@/components/Skeleton'
import { EmptyState, ErrorState } from '@/components/States'
import { StatusBadge } from '@/components/StatusBadge'
import { useDeviceHistory } from '@/api/devices'
import { TelemetryChart } from '@/features/telemetry/TelemetryChart'
import type { Device } from '@/types/telemetry'
import { formatCoordinates, formatHumidity, formatRelativeTime, formatTemperature } from '@/utils/format'

interface DeviceDetailPanelProps {
  device: Device
  onClose: () => void
  now: number
}

export function DeviceDetailPanel({ device, onClose, now }: DeviceDetailPanelProps) {
  const history = useDeviceHistory(device.device_id)
  const closeRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    closeRef.current?.focus()
  }, [device.device_id])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }

    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  const readings = history.data?.readings ?? []

  return (
    <aside
      role="dialog"
      aria-modal="false"
      aria-label={`Details for ${device.device_id}`}
      className="flex h-full w-full flex-col overflow-y-auto border-l border-line bg-surface-raised shadow-panel"
    >
      <header className="sticky top-0 z-10 flex items-start justify-between gap-4 border-b border-line bg-surface-raised px-5 py-4">
        <div>
          <p className="metric-label">Device</p>
          <h2 className="mt-1 font-mono text-base font-semibold text-ink-strong">{device.device_id}</h2>
          <div className="mt-2 flex items-center gap-2">
            <StatusBadge status={device.status} />
            <span className="text-xs text-ink-muted">Last seen {formatRelativeTime(device.last_seen_at, now)}</span>
          </div>
        </div>

        <button
          ref={closeRef}
          type="button"
          onClick={onClose}
          aria-label="Close device details"
          className="rounded-md border border-line px-2 py-1 text-xs font-semibold text-ink-muted transition-colors duration-150 hover:bg-surface-sunken hover:text-ink-strong"
        >
          Close
        </button>
      </header>

      <div className="space-y-5 px-5 py-5">
        <dl className="grid grid-cols-2 gap-3">
          <div className="rounded-lg border border-line bg-surface-base px-3 py-2">
            <dt className="metric-label">Temperature</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums text-metric-temperature">
              {formatTemperature(device.last_temperature_c)}
            </dd>
          </div>
          <div className="rounded-lg border border-line bg-surface-base px-3 py-2">
            <dt className="metric-label">Humidity</dt>
            <dd className="mt-1 text-lg font-semibold tabular-nums text-metric-humidity">
              {formatHumidity(device.last_humidity_pct)}
            </dd>
          </div>
          <div className="col-span-2 rounded-lg border border-line bg-surface-base px-3 py-2">
            <dt className="metric-label">Coordinates</dt>
            <dd className="mt-1 font-mono text-sm text-ink-strong">
              {formatCoordinates(device.location.latitude, device.location.longitude)}
            </dd>
          </div>
        </dl>

        <section aria-label="Historical telemetry" className="space-y-4">
          <div className="flex items-baseline justify-between">
            <h3 className="text-sm font-semibold text-ink-strong">Last hour</h3>
            <span className="text-xs text-ink-muted">
              {history.isSuccess ? `${readings.length} readings` : ''}
            </span>
          </div>

          {history.isPending && <SkeletonRows rows={2} className="h-40" />}

          {history.isError && (
            <ErrorState
              title="Could not load history"
              description={history.error instanceof Error ? history.error.message : 'Unknown error'}
              action={
                <button
                  type="button"
                  onClick={() => void history.refetch()}
                  className="mt-2 rounded-md border border-line bg-surface-raised px-3 py-1.5 text-xs font-semibold text-ink-strong"
                >
                  Retry
                </button>
              }
            />
          )}

          {history.isSuccess && readings.length === 0 && (
            <EmptyState
              title="No readings in the last hour"
              description="This device has not published telemetry recently. Start the simulator, or widen the window with the from/to query parameters."
            />
          )}

          {history.isSuccess && readings.length > 0 && (
            <div className="space-y-5">
              <div>
                <p className="metric-label mb-1">Temperature (°C)</p>
                <TelemetryChart readings={readings} metric="temperature" />
              </div>
              <div>
                <p className="metric-label mb-1">Humidity (%)</p>
                <TelemetryChart readings={readings} metric="humidity" />
              </div>
            </div>
          )}
        </section>
      </div>
    </aside>
  )
}
