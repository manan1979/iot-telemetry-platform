import { useQueryClient } from '@tanstack/react-query'
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'

import { queryKeys } from '@/api/queryKeys'
import { config, websocketUrl } from '@/config'
import { useWebSocket } from '@/hooks/useWebSocket'
import type { ConnectionStatus, Fleet, TelemetryEvent, TelemetryHistory, TelemetryReading } from '@/types/telemetry'
import { applyReadingToDevice, deviceFromReading, mergeReading, summarizeFleet } from '@/utils/telemetry'

interface LiveTelemetryValue {
  status: ConnectionStatus
  reconnectAttempts: number
  lastEventAt: number | null
}

const LiveTelemetryContext = createContext<LiveTelemetryValue | null>(null)

const isTelemetryEvent = (payload: unknown): payload is TelemetryEvent => {
  if (typeof payload !== 'object' || payload === null) return false

  const candidate = payload as { type?: unknown; data?: unknown }
  if (candidate.type !== 'telemetry.update') return false

  const data = candidate.data as Partial<TelemetryReading> | undefined
  return (
    typeof data?.device_id === 'string' &&
    typeof data.timestamp === 'string' &&
    typeof data.temperature_c === 'number' &&
    typeof data.humidity_pct === 'number' &&
    typeof data.location?.latitude === 'number' &&
    typeof data.location?.longitude === 'number'
  )
}

/**
 * Owns the single websocket connection for the app and folds every live reading
 * into the existing TanStack Query caches, so no component re-fetches on an
 * event and no component needs its own socket.
 */
export function LiveTelemetryProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [lastEventAt, setLastEventAt] = useState<number | null>(null)
  const lastSeenTimestamps = useRef(new Map<string, string>())

  const handleMessage = useCallback(
    (payload: unknown) => {
      if (!isTelemetryEvent(payload)) return

      const reading = payload.data

      // Re-delivered or replayed events are dropped before they touch any cache.
      if (lastSeenTimestamps.current.get(reading.device_id) === reading.timestamp) return
      lastSeenTimestamps.current.set(reading.device_id, reading.timestamp)

      queryClient.setQueryData<Fleet>(queryKeys.fleet, (previous) => {
        if (!previous) return previous

        const known = previous.devices.some((device) => device.device_id === reading.device_id)
        const devices = known
          ? previous.devices.map((device) =>
              device.device_id === reading.device_id ? applyReadingToDevice(device, reading) : device,
            )
          : [...previous.devices, deviceFromReading(reading)].sort((a, b) => a.device_id.localeCompare(b.device_id))

        return { devices, summary: summarizeFleet(devices) }
      })

      queryClient.setQueryData<TelemetryHistory>(queryKeys.deviceHistory(reading.device_id), (previous) => {
        if (!previous) return previous

        const readings = mergeReading(previous.readings, reading, config.maxChartPoints)
        if (readings === previous.readings) return previous

        return { ...previous, readings, count: readings.length, to: reading.timestamp }
      })

      setLastEventAt(Date.now())
    },
    [queryClient],
  )

  const url = useMemo(websocketUrl, [])
  const { status, reconnectAttempts } = useWebSocket({ url, onMessage: handleMessage })

  // Anything ingested while the socket was down was never broadcast to this
  // client, so a reconnect resyncs from REST instead of leaving a hole in the
  // fleet state and the open history window.
  const hasConnected = useRef(false)
  useEffect(() => {
    if (status !== 'open') return

    if (hasConnected.current) {
      lastSeenTimestamps.current.clear()
      void queryClient.invalidateQueries({ queryKey: queryKeys.fleet })
      void queryClient.invalidateQueries({ queryKey: ['telemetry', 'history'] })
    }
    hasConnected.current = true
  }, [queryClient, status])

  const value = useMemo<LiveTelemetryValue>(
    () => ({ status, reconnectAttempts, lastEventAt }),
    [lastEventAt, reconnectAttempts, status],
  )

  return <LiveTelemetryContext.Provider value={value}>{children}</LiveTelemetryContext.Provider>
}

export function useLiveTelemetry(): LiveTelemetryValue {
  const value = useContext(LiveTelemetryContext)
  if (!value) {
    throw new Error('useLiveTelemetry must be used inside a LiveTelemetryProvider')
  }
  return value
}
