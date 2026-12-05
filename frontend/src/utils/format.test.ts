import { describe, expect, it } from 'vitest'

import { formatCoordinates, formatHumidity, formatRelativeTime, formatTemperature } from '@/utils/format'

describe('formatters', () => {
  it('formats readings with units and one decimal', () => {
    expect(formatTemperature(24.64)).toBe('24.6 °C')
    expect(formatHumidity(58.25)).toBe('58.3 %')
  })

  it('renders a dash for missing readings', () => {
    expect(formatTemperature(null)).toBe('—')
    expect(formatHumidity(undefined)).toBe('—')
  })

  it('formats coordinates to four decimals', () => {
    expect(formatCoordinates(12.97162, 77.594612)).toBe('12.9716, 77.5946')
  })
})

describe('formatRelativeTime', () => {
  const now = Date.UTC(2026, 11, 1, 10, 0, 0)
  const ago = (ms: number) => new Date(now - ms).toISOString()

  it('describes recent and older timestamps', () => {
    expect(formatRelativeTime(ago(1_000), now)).toBe('just now')
    expect(formatRelativeTime(ago(12_000), now)).toBe('12s ago')
    expect(formatRelativeTime(ago(5 * 60_000), now)).toBe('5m ago')
    expect(formatRelativeTime(ago(3 * 3_600_000), now)).toBe('3h ago')
    expect(formatRelativeTime(ago(2 * 86_400_000), now)).toBe('2d ago')
  })

  it('handles missing and invalid input', () => {
    expect(formatRelativeTime(null, now)).toBe('never')
    expect(formatRelativeTime('nope', now)).toBe('never')
  })
})
