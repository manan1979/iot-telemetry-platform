import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { queryKeys } from '@/api/queryKeys'
import { LiveTelemetryProvider, useLiveTelemetry } from '@/features/telemetry/LiveTelemetryProvider'
import type { Device, Fleet, TelemetryHistory, TelemetryReading } from '@/types/telemetry'

class MockWebSocket {
  static instances: MockWebSocket[] = []

  onopen: (() => void) | null = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  onmessage: ((event: MessageEvent<string>) => void) | null = null

  constructor(readonly url: string) {
    MockWebSocket.instances.push(this)
  }

  close() {
    this.onclose?.()
  }

  static latest(): MockWebSocket {
    const socket = MockWebSocket.instances.at(-1)
    if (!socket) throw new Error('no socket was created')
    return socket
  }
}

const at = (seconds: number) => new Date(Date.UTC(2026, 11, 1, 9, 15, seconds)).toISOString()

const reading = (overrides: Partial<TelemetryReading> = {}): TelemetryReading => ({
  device_id: 'sensor-001',
  timestamp: at(5),
  temperature_c: 26.1,
  humidity_pct: 61.4,
  location: { latitude: 12.9716, longitude: 77.5946 },
  ...overrides,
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

function StatusProbe() {
  const { status, lastEventAt } = useLiveTelemetry()
  return (
    <div>
      <span data-testid="status">{status}</span>
      <span data-testid="last-event">{lastEventAt === null ? 'none' : 'received'}</span>
    </div>
  )
}

const send = (payload: unknown) =>
  act(() => {
    MockWebSocket.latest().onmessage?.({ data: JSON.stringify(payload) } as MessageEvent<string>)
  })

let queryClient: QueryClient

const renderProvider = () => {
  queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <LiveTelemetryProvider>
        <StatusProbe />
      </LiveTelemetryProvider>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  MockWebSocket.instances = []
  vi.stubGlobal('WebSocket', MockWebSocket)
})

afterEach(() => {
  vi.unstubAllGlobals()
  queryClient?.clear()
})

describe('LiveTelemetryProvider', () => {
  it('opens a single socket for the whole tree', () => {
    renderProvider()

    expect(MockWebSocket.instances).toHaveLength(1)
    expect(MockWebSocket.latest().url).toContain('/api/v1/ws')
    expect(screen.getByTestId('status')).toHaveTextContent('connecting')

    act(() => MockWebSocket.latest().onopen?.())
    expect(screen.getByTestId('status')).toHaveTextContent('open')
  })

  it('patches the cached fleet in place instead of refetching', () => {
    renderProvider()
    queryClient.setQueryData<Fleet>(queryKeys.fleet, {
      devices: [device(), device({ device_id: 'sensor-002', last_seen_at: at(0) })],
      summary: {
        total_devices: 2,
        online_devices: 2,
        offline_devices: 0,
        average_temperature_c: 20,
        average_humidity_pct: 50,
      },
    })

    send({ type: 'telemetry.update', data: reading() })

    const fleet = queryClient.getQueryData<Fleet>(queryKeys.fleet)
    expect(fleet?.devices[0]?.last_temperature_c).toBe(26.1)
    expect(fleet?.devices[0]?.last_seen_at).toBe(at(5))
    expect(fleet?.devices[1]?.last_temperature_c).toBe(20)
    expect(fleet?.summary.average_temperature_c).toBe(23.1)
    expect(screen.getByTestId('last-event')).toHaveTextContent('received')
  })

  it('adds a device that reports for the first time', () => {
    renderProvider()
    queryClient.setQueryData<Fleet>(queryKeys.fleet, {
      devices: [device({ device_id: 'sensor-002' })],
      summary: {
        total_devices: 1,
        online_devices: 1,
        offline_devices: 0,
        average_temperature_c: 20,
        average_humidity_pct: 50,
      },
    })

    send({ type: 'telemetry.update', data: reading({ device_id: 'sensor-003' }) })

    const fleet = queryClient.getQueryData<Fleet>(queryKeys.fleet)
    expect(fleet?.devices.map((item) => item.device_id)).toEqual(['sensor-002', 'sensor-003'])
    expect(fleet?.summary.total_devices).toBe(2)
  })

  it('merges live readings into an open history window without duplicates', () => {
    renderProvider()
    queryClient.setQueryData<TelemetryHistory>(queryKeys.deviceHistory('sensor-001'), {
      device_id: 'sensor-001',
      from: at(0),
      to: at(0),
      count: 1,
      has_more: false,
      readings: [reading({ timestamp: at(0), temperature_c: 20 })],
    })

    send({ type: 'telemetry.update', data: reading({ timestamp: at(5) }) })
    send({ type: 'telemetry.update', data: reading({ timestamp: at(5) }) })

    const history = queryClient.getQueryData<TelemetryHistory>(queryKeys.deviceHistory('sensor-001'))
    expect(history?.readings.map((item) => item.timestamp)).toEqual([at(0), at(5)])
    expect(history?.count).toBe(2)
  })

  it('does not create a history cache for a device nobody is viewing', () => {
    renderProvider()

    send({ type: 'telemetry.update', data: reading({ device_id: 'sensor-009' }) })

    expect(queryClient.getQueryData(queryKeys.deviceHistory('sensor-009'))).toBeUndefined()
  })

  it('ignores frames that are not valid telemetry events', () => {
    renderProvider()
    queryClient.setQueryData<Fleet>(queryKeys.fleet, {
      devices: [device()],
      summary: {
        total_devices: 1,
        online_devices: 1,
        offline_devices: 0,
        average_temperature_c: 20,
        average_humidity_pct: 50,
      },
    })

    send({ type: 'device.status', data: { device_id: 'sensor-001' } })
    send({ type: 'telemetry.update', data: { device_id: 'sensor-001' } })
    send({ type: 'telemetry.update', data: { ...reading(), temperature_c: 'hot' } })
    send(['unexpected'])

    expect(queryClient.getQueryData<Fleet>(queryKeys.fleet)?.devices[0]?.last_temperature_c).toBe(20)
    expect(screen.getByTestId('last-event')).toHaveTextContent('none')
  })
})

describe('LiveTelemetryProvider resynchronisation', () => {
  it('refetches after a reconnect but not on the first connect', async () => {
    renderProvider()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')

    act(() => MockWebSocket.latest().onopen?.())
    expect(invalidate).not.toHaveBeenCalled()

    act(() => MockWebSocket.latest().onclose?.())
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 800))
    })
    act(() => MockWebSocket.latest().onopen?.())

    expect(invalidate).toHaveBeenCalledWith({ queryKey: queryKeys.fleet })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['telemetry', 'history'] })
  })
})
