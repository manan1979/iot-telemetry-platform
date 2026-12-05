export interface Location {
  latitude: number
  longitude: number
}

export interface TelemetryReading {
  device_id: string
  timestamp: string
  temperature_c: number
  humidity_pct: number
  location: Location
  received_at?: string
}

export type DeviceStatus = 'online' | 'offline'

export interface Device {
  device_id: string
  location: Location
  last_temperature_c: number | null
  last_humidity_pct: number | null
  last_seen_at: string | null
  created_at: string
  updated_at: string
  status: DeviceStatus
}

export interface FleetSummary {
  total_devices: number
  online_devices: number
  offline_devices: number
  average_temperature_c: number | null
  average_humidity_pct: number | null
}

export interface Fleet {
  devices: Device[]
  summary: FleetSummary
}

export interface TelemetryHistory {
  device_id: string
  from: string
  to: string
  count: number
  has_more: boolean
  readings: TelemetryReading[]
}

export interface TelemetryEvent {
  type: 'telemetry.update'
  data: TelemetryReading
}

export type ConnectionStatus = 'connecting' | 'open' | 'reconnecting' | 'closed'
