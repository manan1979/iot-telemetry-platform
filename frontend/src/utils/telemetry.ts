import { config } from '@/config'
import type { Device, DeviceStatus, FleetSummary, TelemetryReading } from '@/types/telemetry'

export const isValidLocation = (latitude: number, longitude: number): boolean =>
  Number.isFinite(latitude) &&
  Number.isFinite(longitude) &&
  Math.abs(latitude) <= 90 &&
  Math.abs(longitude) <= 180 &&
  !(latitude === 0 && longitude === 0)

/**
 * Recomputes status on the client so a device that stops reporting turns
 * offline between fleet refetches instead of staying stale.
 */
export function deviceStatus(
  lastSeenAt: string | null,
  now: number,
  thresholdMs: number = config.onlineThresholdMs,
): DeviceStatus {
  if (!lastSeenAt) return 'offline'

  const timestamp = new Date(lastSeenAt).getTime()
  if (Number.isNaN(timestamp)) return 'offline'

  return now - timestamp <= thresholdMs ? 'online' : 'offline'
}

export function withLiveStatus(devices: Device[], now: number): Device[] {
  return devices.map((device) => {
    const status = deviceStatus(device.last_seen_at, now)
    return status === device.status ? device : { ...device, status }
  })
}

export function summarizeFleet(devices: Device[]): FleetSummary {
  const online = devices.filter((device) => device.status === 'online')

  const average = (values: number[]): number | null =>
    values.length === 0 ? null : Math.round((values.reduce((sum, value) => sum + value, 0) / values.length) * 10) / 10

  return {
    total_devices: devices.length,
    online_devices: online.length,
    offline_devices: devices.length - online.length,
    average_temperature_c: average(
      online.map((device) => device.last_temperature_c).filter((value): value is number => value !== null),
    ),
    average_humidity_pct: average(
      online.map((device) => device.last_humidity_pct).filter((value): value is number => value !== null),
    ),
  }
}

/**
 * Merges a live reading into an existing history series: duplicates are
 * ignored, out-of-order readings are inserted in place, and the series is
 * trimmed from the front so memory stays bounded.
 */
export function mergeReading(
  readings: TelemetryReading[],
  incoming: TelemetryReading,
  maxPoints: number = config.maxChartPoints,
): TelemetryReading[] {
  const incomingAt = new Date(incoming.timestamp).getTime()
  if (Number.isNaN(incomingAt)) return readings

  const last = readings[readings.length - 1]
  if (last && new Date(last.timestamp).getTime() === incomingAt) return readings

  let merged: TelemetryReading[]
  if (!last || new Date(last.timestamp).getTime() < incomingAt) {
    merged = [...readings, incoming]
  } else {
    const index = readings.findIndex((reading) => new Date(reading.timestamp).getTime() >= incomingAt)
    if (index >= 0 && new Date(readings[index]!.timestamp).getTime() === incomingAt) return readings
    merged = [...readings.slice(0, index), incoming, ...readings.slice(index)]
  }

  return merged.length > maxPoints ? merged.slice(merged.length - maxPoints) : merged
}

export function applyReadingToDevice(device: Device, reading: TelemetryReading): Device {
  const current = device.last_seen_at ? new Date(device.last_seen_at).getTime() : -Infinity
  const incoming = new Date(reading.timestamp).getTime()
  if (Number.isNaN(incoming) || incoming < current) return device

  return {
    ...device,
    last_temperature_c: reading.temperature_c,
    last_humidity_pct: reading.humidity_pct,
    last_seen_at: reading.timestamp,
    location: reading.location,
    status: 'online',
  }
}

export function deviceFromReading(reading: TelemetryReading): Device {
  return {
    device_id: reading.device_id,
    location: reading.location,
    last_temperature_c: reading.temperature_c,
    last_humidity_pct: reading.humidity_pct,
    last_seen_at: reading.timestamp,
    created_at: reading.timestamp,
    updated_at: reading.timestamp,
    status: 'online',
  }
}
