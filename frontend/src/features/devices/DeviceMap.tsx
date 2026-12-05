import 'leaflet/dist/leaflet.css'

import L from 'leaflet'
import { useEffect, useMemo, useRef } from 'react'
import { MapContainer, Marker, Popup, TileLayer, Tooltip, useMap } from 'react-leaflet'

import { StatusBadge } from '@/components/StatusBadge'
import type { Device } from '@/types/telemetry'
import { formatCoordinates, formatHumidity, formatRelativeTime, formatTemperature } from '@/utils/format'
import { isValidLocation } from '@/utils/telemetry'

interface DeviceMapProps {
  devices: Device[]
  selectedDeviceID: string | null
  onSelect: (deviceID: string) => void
  now: number
}

const DEFAULT_CENTER: [number, number] = [12.9716, 77.5946]
const DEFAULT_ZOOM = 11

/** Icons are cached per visual state, so a telemetry update moves a marker instead of recreating it. */
const iconCache = new Map<string, L.DivIcon>()

const markerIcon = (status: Device['status'], selected: boolean): L.DivIcon => {
  const key = `${status}:${selected}`
  const cached = iconCache.get(key)
  if (cached) return cached

  const icon = L.divIcon({
    className: `device-marker${selected ? ' device-marker--selected' : ''}`,
    html: `<span class="device-marker__pin device-marker__pin--${status}"></span>`,
    iconSize: [18, 18],
    iconAnchor: [9, 9],
    tooltipAnchor: [0, -12],
    popupAnchor: [0, -10],
  })

  iconCache.set(key, icon)
  return icon
}

/**
 * Fits the viewport to the fleet only when the set of located devices changes.
 * Refitting on every reading would fight the user's own panning and zooming.
 */
function FitToDevices({ devices }: { devices: Device[] }) {
  const map = useMap()
  const signatureRef = useRef<string>('')

  const signature = devices.map((device) => device.device_id).join('|')

  useEffect(() => {
    if (signature === signatureRef.current || devices.length === 0) return
    signatureRef.current = signature

    const bounds = L.latLngBounds(devices.map((device) => [device.location.latitude, device.location.longitude]))
    map.fitBounds(bounds, { padding: [48, 48], maxZoom: 14, animate: false })
  }, [devices, map, signature])

  return null
}

export function DeviceMap({ devices, selectedDeviceID, onSelect, now }: DeviceMapProps) {
  const located = useMemo(
    () => devices.filter((device) => isValidLocation(device.location.latitude, device.location.longitude)),
    [devices],
  )

  return (
    <div className="relative h-[420px] w-full overflow-hidden rounded-lg border border-line">
      <MapContainer
        center={DEFAULT_CENTER}
        zoom={DEFAULT_ZOOM}
        scrollWheelZoom
        className="h-full w-full"
        attributionControl
      >
        <TileLayer
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          maxZoom={19}
        />

        <FitToDevices devices={located} />

        {located.map((device) => (
          <Marker
            key={device.device_id}
            position={[device.location.latitude, device.location.longitude]}
            icon={markerIcon(device.status, device.device_id === selectedDeviceID)}
            eventHandlers={{ click: () => onSelect(device.device_id) }}
          >
            <Tooltip className="device-bubble" direction="top" offset={[0, -6]} permanent>
              <span className="text-metric-temperature">{formatTemperature(device.last_temperature_c)}</span>
              <span className="px-1 text-line-strong">|</span>
              <span className="text-metric-humidity">{formatHumidity(device.last_humidity_pct)}</span>
            </Tooltip>

            <Popup>
              <div className="min-w-[180px] space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-[13px] font-semibold text-ink-strong">{device.device_id}</span>
                  <StatusBadge status={device.status} />
                </div>
                <dl className="space-y-1 text-xs text-ink-muted">
                  <div className="flex justify-between gap-3">
                    <dt>Temperature</dt>
                    <dd className="font-semibold text-ink-strong">{formatTemperature(device.last_temperature_c)}</dd>
                  </div>
                  <div className="flex justify-between gap-3">
                    <dt>Humidity</dt>
                    <dd className="font-semibold text-ink-strong">{formatHumidity(device.last_humidity_pct)}</dd>
                  </div>
                  <div className="flex justify-between gap-3">
                    <dt>Coordinates</dt>
                    <dd className="font-mono text-ink-strong">
                      {formatCoordinates(device.location.latitude, device.location.longitude)}
                    </dd>
                  </div>
                  <div className="flex justify-between gap-3">
                    <dt>Last seen</dt>
                    <dd className="text-ink-strong">{formatRelativeTime(device.last_seen_at, now)}</dd>
                  </div>
                </dl>
              </div>
            </Popup>
          </Marker>
        ))}
      </MapContainer>

      {located.length === 0 && (
        <div className="pointer-events-none absolute inset-0 grid place-items-center bg-surface-base/80">
          <p className="rounded-md border border-line bg-surface-raised px-3 py-2 text-xs text-ink-muted shadow-card">
            No device locations reported yet.
          </p>
        </div>
      )}
    </div>
  )
}
