import { cn } from '@/utils/format'

interface StatCardProps {
  label: string
  value: string
  hint?: string
  tone?: 'default' | 'online' | 'offline' | 'temperature' | 'humidity'
  loading?: boolean
}

const toneRing: Record<NonNullable<StatCardProps['tone']>, string> = {
  default: 'bg-ink-faint',
  online: 'bg-signal-online',
  offline: 'bg-signal-offline',
  temperature: 'bg-metric-temperature',
  humidity: 'bg-metric-humidity',
}

export function StatCard({ label, value, hint, tone = 'default', loading = false }: StatCardProps) {
  return (
    <div className="rounded-xl border border-line bg-surface-raised px-5 py-4 shadow-card">
      <div className="flex items-center gap-2">
        <span className={cn('h-1.5 w-1.5 rounded-full', toneRing[tone])} aria-hidden="true" />
        <span className="metric-label">{label}</span>
      </div>

      {loading ? (
        <div className="mt-3 h-7 w-20 animate-pulse rounded bg-surface-sunken" />
      ) : (
        <p className="mt-2 text-2xl font-semibold tabular-nums tracking-tight text-ink-strong">{value}</p>
      )}

      {hint && <p className="mt-1 text-xs text-ink-muted">{hint}</p>}
    </div>
  )
}
