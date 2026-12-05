const number = (raw: string | undefined, fallback: number): number => {
  const parsed = Number(raw)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback
}

const apiBaseUrl = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/+$/, '')

export const config = {
  apiBaseUrl,
  /** Mirrors the backend DEVICE_ONLINE_THRESHOLD so the UI can age a device out between refetches. */
  onlineThresholdMs: number(import.meta.env.VITE_DEVICE_ONLINE_THRESHOLD_MS, 20_000),
  /** Upper bound on points held per device chart, which caps memory on a long-running dashboard. */
  maxChartPoints: number(import.meta.env.VITE_MAX_CHART_POINTS, 1_200),
  /** Cheap periodic re-render so relative times and online badges stay truthful. */
  clockTickMs: 5_000,
  historyWindowMs: 60 * 60 * 1000,
} as const

export const websocketUrl = (): string => {
  const base = apiBaseUrl || window.location.origin
  const url = new URL('/api/v1/ws', base)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  return url.toString()
}
