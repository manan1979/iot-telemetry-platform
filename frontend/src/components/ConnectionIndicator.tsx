import type { ConnectionStatus } from '@/types/telemetry'
import { cn, formatRelativeTime } from '@/utils/format'

interface ConnectionIndicatorProps {
  status: ConnectionStatus
  lastEventAt: number | null
  now: number
}

const copy: Record<ConnectionStatus, { label: string; dot: string; text: string }> = {
  connecting: { label: 'Connecting', dot: 'bg-signal-warn', text: 'text-signal-warn' },
  open: { label: 'Live', dot: 'bg-signal-online', text: 'text-signal-online' },
  reconnecting: { label: 'Reconnecting', dot: 'bg-signal-warn', text: 'text-signal-warn' },
  closed: { label: 'Disconnected', dot: 'bg-signal-danger', text: 'text-signal-danger' },
}

export function ConnectionIndicator({ status, lastEventAt, now }: ConnectionIndicatorProps) {
  const { label, dot, text } = copy[status]

  return (
    <div className="flex items-center gap-4">
      <div
        className="flex items-center gap-2 rounded-full border border-line bg-surface-raised px-3 py-1.5"
        role="status"
        aria-live="polite"
      >
        <span
          className={cn('h-1.5 w-1.5 rounded-full', dot, status === 'open' && 'animate-pulse')}
          aria-hidden="true"
        />
        <span className={cn('text-xs font-semibold', text)}>{label}</span>
      </div>

      <p className="hidden text-xs text-ink-muted sm:block">
        Last update{' '}
        <span className="font-medium text-ink">
          {lastEventAt === null ? 'pending' : formatRelativeTime(new Date(lastEventAt).toISOString(), now)}
        </span>
      </p>
    </div>
  )
}
