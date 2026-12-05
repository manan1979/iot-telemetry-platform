import { useQuery } from '@tanstack/react-query'

import { apiGet } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import { config } from '@/config'
import type { Fleet, TelemetryHistory } from '@/types/telemetry'

export const fetchFleet = (signal?: AbortSignal) => apiGet<Fleet>('/api/v1/devices', { signal })

export const fetchDeviceHistory = (deviceID: string, signal?: AbortSignal) =>
  apiGet<TelemetryHistory>(`/api/v1/devices/${encodeURIComponent(deviceID)}/telemetry`, { signal })

export function useFleet() {
  return useQuery({
    queryKey: queryKeys.fleet,
    queryFn: ({ signal }) => fetchFleet(signal),
    // Live telemetry patches this cache, so polling is only a safety net for
    // devices that appear or disappear while the socket is healthy.
    refetchInterval: 30_000,
    staleTime: 5_000,
  })
}

export function useDeviceHistory(deviceID: string | null) {
  return useQuery({
    queryKey: queryKeys.deviceHistory(deviceID ?? ''),
    queryFn: ({ signal }) => fetchDeviceHistory(deviceID as string, signal),
    enabled: deviceID !== null,
    // Websocket events are merged into this cache; refetching the whole hour on
    // every reading would be wasteful, so the window is only reloaded on focus.
    staleTime: config.historyWindowMs,
    refetchOnWindowFocus: true,
  })
}
