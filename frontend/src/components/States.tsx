import type { ReactNode } from 'react'

interface StateProps {
  title: string
  description: ReactNode
  action?: ReactNode
}

export function EmptyState({ title, description, action }: StateProps) {
  return (
    <div className="flex flex-col items-center justify-center gap-2 px-6 py-10 text-center">
      <h3 className="text-sm font-semibold text-ink-strong">{title}</h3>
      <p className="max-w-md text-xs leading-relaxed text-ink-muted">{description}</p>
      {action}
    </div>
  )
}

export function ErrorState({ title, description, action }: StateProps) {
  return (
    <div
      role="alert"
      className="flex flex-col items-center justify-center gap-2 rounded-lg border border-signal-danger/20 bg-signal-danger/[0.04] px-6 py-8 text-center"
    >
      <h3 className="text-sm font-semibold text-signal-danger">{title}</h3>
      <p className="max-w-md text-xs leading-relaxed text-ink-muted">{description}</p>
      {action}
    </div>
  )
}
