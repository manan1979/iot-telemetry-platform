const temperatureFormatter = new Intl.NumberFormat(undefined, {
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
})

const coordinateFormatter = new Intl.NumberFormat(undefined, {
  minimumFractionDigits: 4,
  maximumFractionDigits: 4,
})

const timeFormatter = new Intl.DateTimeFormat(undefined, {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
})

export const formatTemperature = (value: number | null | undefined): string =>
  value === null || value === undefined ? '—' : `${temperatureFormatter.format(value)} °C`

export const formatHumidity = (value: number | null | undefined): string =>
  value === null || value === undefined ? '—' : `${temperatureFormatter.format(value)} %`

export const formatCoordinates = (latitude: number, longitude: number): string =>
  `${coordinateFormatter.format(latitude)}, ${coordinateFormatter.format(longitude)}`

export const formatClockTime = (iso: string | null | undefined): string => {
  if (!iso) return '—'
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? '—' : timeFormatter.format(date)
}

export function formatRelativeTime(iso: string | null | undefined, now: number = Date.now()): string {
  if (!iso) return 'never'

  const timestamp = new Date(iso).getTime()
  if (Number.isNaN(timestamp)) return 'never'

  const seconds = Math.round((now - timestamp) / 1000)
  if (seconds < 0) return 'just now'
  if (seconds < 5) return 'just now'
  if (seconds < 60) return `${seconds}s ago`

  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes}m ago`

  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h ago`

  return `${Math.floor(hours / 24)}d ago`
}

export const cn = (...classes: Array<string | false | null | undefined>): string =>
  classes.filter(Boolean).join(' ')
