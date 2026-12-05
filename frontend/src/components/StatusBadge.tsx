import type { DeviceStatus } from '@/types/telemetry'
import { cn } from '@/utils/format'

export function StatusBadge({ status, className }: { status: DeviceStatus; className?: string }) {
  const online = status === 'online'

  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-semibold',
        online ? 'bg-signal-onlineSoft text-signal-online' : 'bg-signal-offlineSoft text-ink-muted',
        className,
      )}
    >
      <span className={cn('h-1.5 w-1.5 rounded-full', online ? 'bg-signal-online' : 'bg-signal-offline')} />
      {online ? 'Online' : 'Offline'}
    </span>
  )
}
