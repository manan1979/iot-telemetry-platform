import { StatCard } from '@/components/StatCard'
import type { FleetSummary } from '@/types/telemetry'
import { formatHumidity, formatTemperature } from '@/utils/format'

interface SummaryCardsProps {
  summary: FleetSummary
  loading: boolean
}

export function SummaryCards({ summary, loading }: SummaryCardsProps) {
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-5">
      <StatCard label="Total devices" value={String(summary.total_devices)} loading={loading} />
      <StatCard label="Online" value={String(summary.online_devices)} tone="online" loading={loading} />
      <StatCard label="Offline" value={String(summary.offline_devices)} tone="offline" loading={loading} />
      <StatCard
        label="Avg temperature"
        value={formatTemperature(summary.average_temperature_c)}
        hint="Online devices only"
        tone="temperature"
        loading={loading}
      />
      <StatCard
        label="Avg humidity"
        value={formatHumidity(summary.average_humidity_pct)}
        hint="Online devices only"
        tone="humidity"
        loading={loading}
      />
    </div>
  )
}
