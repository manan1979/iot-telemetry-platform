import { describe, expect, it } from 'vitest'

import type { Device, TelemetryReading } from '@/types/telemetry'
import {
  applyReadingToDevice,
  deviceStatus,
  isValidLocation,
  mergeReading,
  summarizeFleet,
  withLiveStatus,
} from '@/utils/telemetry'

const at = (seconds: number) => new Date(Date.UTC(2026, 11, 1, 9, 15, seconds)).toISOString()

const reading = (seconds: number, temperature = 24.6, humidity = 58.2): TelemetryReading => ({
  device_id: 'sensor-001',
  timestamp: at(seconds),
  temperature_c: temperature,
  humidity_pct: humidity,
  location: { latitude: 12.9716, longitude: 77.5946 },
})

const device = (overrides: Partial<Device> = {}): Device => ({
  device_id: 'sensor-001',
  location: { latitude: 12.9716, longitude: 77.5946 },
  last_temperature_c: 20,
  last_humidity_pct: 50,
  last_seen_at: at(0),
  created_at: at(0),
  updated_at: at(0),
  status: 'online',
  ...overrides,
})

describe('deviceStatus', () => {
  const now = new Date(at(60)).getTime()

  it('is offline when the device has never reported', () => {
    expect(deviceStatus(null, now, 20_000)).toBe('offline')
  })

  it('is online inside the threshold and offline outside it', () => {
    expect(deviceStatus(at(45), now, 20_000)).toBe('online')
    expect(deviceStatus(at(40), now, 20_000)).toBe('online')
    expect(deviceStatus(at(39), now, 20_000)).toBe('offline')
  })

  it('is offline for an unparsable timestamp', () => {
    expect(deviceStatus('not-a-date', now, 20_000)).toBe('offline')
  })
})

describe('withLiveStatus', () => {
  it('ages a device out without touching the others', () => {
    const now = new Date(at(120)).getTime()
    const fresh = device({ device_id: 'sensor-002', last_seen_at: at(119) })
    const stale = device({ device_id: 'sensor-001', last_seen_at: at(0) })

    const result = withLiveStatus([stale, fresh], now)

    expect(result[0]?.status).toBe('offline')
    expect(result[1]?.status).toBe('online')
    // Unchanged devices keep their identity so React can skip re-rendering them.
    expect(result[1]).toBe(fresh)
  })
})

describe('summarizeFleet', () => {
  it('averages online devices only', () => {
    const summary = summarizeFleet([
      device({ device_id: 'sensor-001', last_temperature_c: 20, last_humidity_pct: 40 }),
      device({ device_id: 'sensor-002', last_temperature_c: 30, last_humidity_pct: 60 }),
      device({ device_id: 'sensor-003', last_temperature_c: 100, last_humidity_pct: 100, status: 'offline' }),
    ])

    expect(summary).toEqual({
      total_devices: 3,
      online_devices: 2,
      offline_devices: 1,
      average_temperature_c: 25,
      average_humidity_pct: 50,
    })
  })

  it('reports null averages when nothing is online', () => {
    const summary = summarizeFleet([device({ status: 'offline' })])

    expect(summary.average_temperature_c).toBeNull()
    expect(summary.average_humidity_pct).toBeNull()
  })

  it('handles an empty fleet', () => {
    expect(summarizeFleet([]).total_devices).toBe(0)
  })
})

describe('mergeReading', () => {
  it('appends a newer reading', () => {
    const series = [reading(0), reading(5)]

    const merged = mergeReading(series, reading(10))

    expect(merged).toHaveLength(3)
    expect(merged[2]?.timestamp).toBe(at(10))
  })

  it('ignores a duplicate timestamp', () => {
    const series = [reading(0), reading(5)]

    expect(mergeReading(series, reading(5))).toBe(series)
    expect(mergeReading(series, reading(0))).toBe(series)
  })

  it('inserts an out-of-order reading in timestamp order', () => {
    const series = [reading(0), reading(10)]

    const merged = mergeReading(series, reading(5))

    expect(merged.map((item) => item.timestamp)).toEqual([at(0), at(5), at(10)])
  })

  it('trims the oldest points once the cap is reached', () => {
    const series = [reading(0), reading(5), reading(10)]

    const merged = mergeReading(series, reading(15), 3)

    expect(merged).toHaveLength(3)
    expect(merged[0]?.timestamp).toBe(at(5))
    expect(merged[2]?.timestamp).toBe(at(15))
  })

  it('ignores a reading with an invalid timestamp', () => {
    const series = [reading(0)]

    expect(mergeReading(series, { ...reading(5), timestamp: 'nope' })).toBe(series)
  })

  it('seeds an empty series', () => {
    expect(mergeReading([], reading(0))).toHaveLength(1)
  })
})

describe('applyReadingToDevice', () => {
  it('applies a newer reading', () => {
    const updated = applyReadingToDevice(device({ last_seen_at: at(0) }), reading(5, 26.1, 61.4))

    expect(updated.last_temperature_c).toBe(26.1)
    expect(updated.last_humidity_pct).toBe(61.4)
    expect(updated.last_seen_at).toBe(at(5))
    expect(updated.status).toBe('online')
  })

  it('ignores an older reading', () => {
    const current = device({ last_seen_at: at(10), last_temperature_c: 30 })

    expect(applyReadingToDevice(current, reading(5, 1))).toBe(current)
  })
})

describe('isValidLocation', () => {
  it('accepts real coordinates and rejects impossible ones', () => {
    expect(isValidLocation(12.97, 77.59)).toBe(true)
    expect(isValidLocation(91, 10)).toBe(false)
    expect(isValidLocation(10, 181)).toBe(false)
    expect(isValidLocation(0, 0)).toBe(false)
    expect(isValidLocation(Number.NaN, 10)).toBe(false)
  })
})
