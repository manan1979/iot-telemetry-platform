import { StatusBadge } from '@/components/StatusBadge'
import type { Device } from '@/types/telemetry'
import { cn, formatHumidity, formatRelativeTime, formatTemperature } from '@/utils/format'

interface DeviceListProps {
  devices: Device[]
  selectedDeviceID: string | null
  onSelect: (deviceID: string) => void
  now: number
}

export function DeviceList({ devices, selectedDeviceID, onSelect, now }: DeviceListProps) {
  return (
    <ul className="divide-y divide-line" aria-label="Devices">
      {devices.map((device) => {
        const selected = device.device_id === selectedDeviceID

        return (
          <li key={device.device_id}>
            <button
              type="button"
              onClick={() => onSelect(device.device_id)}
              aria-current={selected ? 'true' : undefined}
              className={cn(
                'flex w-full items-center justify-between gap-4 px-5 py-3 text-left transition-colors duration-150',
                selected ? 'bg-accent-soft' : 'hover:bg-surface-sunken',
              )}
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate font-mono text-[13px] font-semibold text-ink-strong">
                    {device.device_id}
                  </span>
                  <StatusBadge status={device.status} />
                </div>
                <p className="mt-0.5 text-xs text-ink-muted">
                  Updated {formatRelativeTime(device.last_seen_at, now)}
                </p>
              </div>

              <div className="flex shrink-0 items-center gap-5 text-right tabular-nums">
                <div>
                  <p className="metric-label">Temp</p>
                  <p className="text-sm font-semibold text-metric-temperature">
                    {formatTemperature(device.last_temperature_c)}
                  </p>
                </div>
                <div>
                  <p className="metric-label">Humidity</p>
                  <p className="text-sm font-semibold text-metric-humidity">
                    {formatHumidity(device.last_humidity_pct)}
                  </p>
                </div>
              </div>
            </button>
          </li>
        )
      })}
    </ul>
  )
}
